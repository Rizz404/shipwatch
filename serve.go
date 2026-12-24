package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Rizz404/shipwatch/internal/notify"
	"github.com/Rizz404/shipwatch/internal/web"
	"golang.org/x/crypto/bcrypt"
)

func trustedProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			a, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("SHIPWATCH_TRUSTED_PROXIES: %q is not an address or range", item)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p)
	}
	return out, nil
}

func serve(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, syncer, err := open()
	if err != nil {
		return err
	}
	defer st.Close()
	trusted, err := trustedProxies(env("SHIPWATCH_TRUSTED_PROXIES", "127.0.0.1/32,::1/128"))
	if err != nil {
		return err
	}
	auth, err := web.NewAuth(os.Getenv("SHIPWATCH_ADMIN_HASH"), os.Getenv("SHIPWATCH_TOTP_SECRET"), time.Now)
	if err != nil {
		return err
	}
	if auth == nil {
		log.Print("login is turned off: SHIPWATCH_ADMIN_HASH and SHIPWATCH_TOTP_SECRET are not both set")
	}
	publicURL := env("SHIPWATCH_PUBLIC_URL", "https://shipwatch.nexlabs.cloud")
	app := &web.Server{Store: st, Auth: auth, Trusted: trusted, Targets: syncer.Targets, Now: time.Now, URL: publicURL}
	if secret := os.Getenv("SHIPWATCH_WEBHOOK_SECRET"); secret != "" {
		app.Webhook = web.Webhook(secret, syncer.Targets, syncer.Refresh)
	}

	enabled, err := notify.Types(os.Getenv("SHIPWATCH_NOTIFY"))
	if err != nil {
		return err
	}
	// Without a bot nothing is recorded, so adding one later sends nothing old.
	var sender *notify.Telegram
	if token, chat := os.Getenv("SHIPWATCH_TELEGRAM_TOKEN"), os.Getenv("SHIPWATCH_TELEGRAM_CHAT_ID"); token != "" && chat != "" {
		sender = notify.NewTelegram(token, chat)
	}

	changed := make(chan struct{}, 1)
	var wait sync.WaitGroup
	wait.Go(func() {
		syncer.Run(ctx, func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		})
	})
	if sender != nil {
		n := &notify.Notifier{Store: st, Enabled: enabled, Now: time.Now, URL: publicURL}
		wait.Go(func() { n.Run(ctx, changed, sender, log.Printf) })
		wait.Go(func() { sender.Listen(ctx, app.Answer, log.Printf) })
	}

	srv := &http.Server{Addr: env("SHIPWATCH_ADDR", "127.0.0.1:8080"), Handler: app.Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	wait.Wait() // before the database closes
	return nil
}

// hashPassword reads a password on stdin and prints its bcrypt hash.
func hashPassword() error {
	pw, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	pw = strings.TrimRight(pw, "\r\n")
	if len(pw) < 12 {
		return errors.New("use a password of at least 12 characters")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	fmt.Println(string(h))
	return nil
}

func printTOTP() {
	secret := web.NewTOTPSecret()
	fmt.Printf("SHIPWATCH_TOTP_SECRET=%s\notpauth://totp/Shipwatch:owner?secret=%s&issuer=Shipwatch\n", secret, secret)
}
