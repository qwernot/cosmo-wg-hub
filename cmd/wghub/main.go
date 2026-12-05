// Command wghub 是 WG-Hub 的统一服务与命令行入口：
// 集成了 Web 控制台、WireGuard 内核/用户态收敛引擎、DDNS 定时更新与云端桥接中继。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"wghub/internal/api"
	"wghub/internal/config"
	"wghub/internal/core"
	"wghub/internal/notify"
	"wghub/internal/reconcile"
	"wghub/internal/secretbox"
	"wghub/internal/service"
	"wghub/internal/store"
	"wghub/internal/traffic"
	"wghub/internal/webui"
	"wghub/internal/wgback"
)

var buildVersion string

func main() {
	// 低内存占用调优：在未显式指定环境变量时收紧 GC 触发阈值与堆软上限。
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(24 << 20)
	}

	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version", "-v", "--version":
			v := buildVersion
			if v == "" {
				v = "1.2.2"
			}
			fmt.Println("wghub", v)
			return
		case "reset-password":
			runResetPassword(args[1:])
			return
		case "reset-2fa":
			runReset2FA(args[1:])
			return
		case "serve":
			args = args[1:]
		}
	}

	cfg := config.Load(args)
	if buildVersion != "" {
		cfg.Version = buildVersion
	}

	if err := cfg.EnsureDirs(); err != nil {
		fmt.Fprintln(os.Stderr, "创建数据目录失败:", err)
		os.Exit(1)
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)

	box, err := secretbox.LoadOrCreate(cfg.MasterKeyPath())
	if err != nil {
		logger.Error("加载主密钥失败", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBPath(), box)
	if err != nil {
		logger.Error("打开数据库失败", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var backend wgback.Backend
	if cfg.Dev {
		backend = wgback.NewMock(cfg.NetStatePath())
		logger.Warn("开发模式已启用：使用内存模拟后端，不会操作真实系统网络")
	} else {
		backend = wgback.New(cfg.NetStatePath())
	}

	if cfg.Cleanup {
		actions, err := backend.Cleanup(ctx)
		for _, a := range actions {
			fmt.Println("·", a)
		}
		if err != nil {
			logger.Error("清理失败", "err", err)
			os.Exit(1)
		}
		if len(actions) == 0 {
			fmt.Println("没有需要清理的网络对象")
		}
		return
	}

	engine := reconcile.New(st, backend, logger)
	if cfg.Once {
		diff, err := engine.Reconcile(ctx)
		if err != nil {
			logger.Error("配置收敛失败", "err", err)
			os.Exit(1)
		}
		if len(diff.Actions) == 0 {
			fmt.Println("配置已是最新，无需变更")
			return
		}
		for _, a := range diff.Actions {
			fmt.Println("·", a)
		}
		return
	}

	planRunner := service.NewBackupPlanRunner(st, cfg.Version, service.BackupPlanEnv{
		OwnDir:         cfg.ShareDir(),
		AuthorizedDirs: cfg.BackupDirs(),
		Dev:            cfg.Dev,
	}, logger)
	engine.SetBackupPlanRunner(planRunner)

	localCore := core.NewLocal(engine)
	svc := service.New(st, localCore, logger, cfg.Version)
	svc.WebPort = cfg.Port
	engine.SetInspector(svc)
	service.SetAssetsNotifier(func(ctx context.Context, ev notify.Event) {
		engine.Notifier().Notify(ctx, ev)
	})

	// 启动后台核心循环：WireGuard 收敛引擎、状态缓存、流量统计、DDNS 定时调度、云端桥接自动同步路由
	go engine.Run(ctx)
	go svc.Cache.Run(ctx, 2*time.Second)
	traffic.New(st, engine.Status, logger).Start(ctx)
	svc.DDNS.Start(ctx)
	svc.StartBridgeSync(ctx)

	assets, err := webui.FS()
	if err != nil {
		logger.Warn("前端静态资源不可用", "err", err)
	}
	srv := api.NewServer(svc, logger, cfg.Version, cfg.ShareDir(), planRunner)

	httpSrv := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Bind, cfg.Port),
		Handler:           srv.Router(assets),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("WG-Hub 服务已启动",
			"addr", httpSrv.Addr,
			"data", cfg.DataDir,
			"backend", backend.Kind(),
			"version", cfg.Version,
			"dev", cfg.Dev,
		)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("Web 服务异常退出", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	logger.Info("WG-Hub 服务已退出")
}

func runResetPassword(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "用法: wghub reset-password <用户名> [新密码] [--data /var/lib/wghub]")
		os.Exit(2)
	}
	username := args[0]
	var newPwd string
	flagArgs := args[1:]
	if len(flagArgs) > 0 && flagArgs[0] != "" && flagArgs[0][0] != '-' {
		newPwd = flagArgs[0]
		flagArgs = flagArgs[1:]
	}
	if newPwd == "" {
		var b [8]byte
		_, _ = rand.Read(b[:])
		newPwd = "Wg" + hex.EncodeToString(b[:])
	}
	cfg := config.Load(flagArgs)
	box, err := secretbox.LoadOrCreate(cfg.MasterKeyPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载主密钥失败:", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBPath(), box)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开数据库失败:", err)
		os.Exit(1)
	}
	defer st.Close()
	svc := service.New(st, nil, slog.Default(), cfg.Version)
	u, err := st.GetUserByUsername(context.Background(), username)
	if err != nil {
		fmt.Fprintln(os.Stderr, "未找到用户:", username)
		os.Exit(1)
	}
	if err := svc.UpdateUser(context.Background(), u.ID, "", 0, newPwd, service.Actor{Username: "cli"}); err != nil {
		fmt.Fprintln(os.Stderr, "重置密码失败:", err)
		os.Exit(1)
	}
	fmt.Printf("用户 %s 密码已重置为: %s\n", username, newPwd)
}

func runReset2FA(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "用法: wghub reset-2fa <用户名> [--data /var/lib/wghub]")
		os.Exit(2)
	}
	username := args[0]
	cfg := config.Load(args[1:])
	box, err := secretbox.LoadOrCreate(cfg.MasterKeyPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载主密钥失败:", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBPath(), box)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开数据库失败:", err)
		os.Exit(1)
	}
	defer st.Close()
	svc := service.New(st, nil, slog.Default(), cfg.Version)
	u, err := st.GetUserByUsername(context.Background(), username)
	if err != nil {
		fmt.Fprintln(os.Stderr, "未找到用户:", username)
		os.Exit(1)
	}
	if err := svc.ResetUserTOTP(context.Background(), u.ID, service.Actor{Username: "cli"}); err != nil {
		fmt.Fprintln(os.Stderr, "关闭二次验证失败:", err)
		os.Exit(1)
	}
	fmt.Printf("用户 %s 的二次验证已关闭\n", username)
}

func newLogger(cfg *config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.SlogLevel()}
	f, err := os.OpenFile(filepath.Join(cfg.LogDir(), "wghub.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(io.MultiWriter(os.Stderr, f), opts))
}
