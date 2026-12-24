package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
	"github.com/cruciblelab/crucible-analytic/internal/panel/web"
)

// lastResort is the two ways back into a deployment from its server, for
// when nobody in the panel can help: a code for somebody who lost their
// password, phone and codes, and an invitation for a new owner when the
// old one is gone.
//
// A shell here can write the same rows by hand, so neither command is a new
// power. They are the ordinary way to do it: the developer password every
// time, a key that ends by itself, a record, and a notice in the panel that
// lets the owner end it first (panel/handedkeys.go).
//
// The keys go to stdout, once. Only their hashes are stored.
type lastResort struct {
	store   *panel.Store
	gate    *devgate.Gate
	baseURL string
	ask     func() (string, error)
}

// recoverAccount prints a one-time code for an existing account.
func (l lastResort) recoverAccount(ctx context.Context, email string) error {
	auth, err := l.authorize(ctx, panel.RecoveryIssueGateAction)
	if err != nil {
		return err
	}
	issued, err := l.store.IssueRecoveryCodeFromShell(ctx, auth, email)
	switch {
	case errors.Is(err, panel.ErrNotFound):
		return errors.New("bu adresle bir hesap yok. Yeni bir sahip için -owner-link kullanın")
	case errors.Is(err, panel.ErrAccountDisabled):
		return errors.New("bu hesap kapatılmış, kodla da açılmaz")
	case err != nil:
		return err
	}

	fmt.Printf("\n%s için tek kullanımlık giriş kodu:\n\n", issued.Email)
	fmt.Printf("    %s\n\n", panel.FormatRecoveryCode(issued.Code))
	fmt.Printf("Kişi şu sayfayı açar, adresini, bu kodu ve yeni parolasını yazar:\n\n    %s%s\n\n",
		l.baseURL, web.RecoveryPath)
	fmt.Println("Telefonu da yoksa \"Telefonuma da erişemiyorum\" kutusunu işaretler.")
	fmt.Printf("Kod bir kez çalışır, %s tarihinde biter ve bir daha gösterilemez.\n",
		issued.ExpiresAt.Format("2006-01-02 15:04 MST"))
	fmt.Println("Kişinin eski kurtarma kodları artık geçersiz.")
	fmt.Println("Bu işlem denetim kaydına yazıldı. Kişi panele girebiliyorsa bunu orada görür.")
	return nil
}

// inviteOwner prints an invitation for a new owner. While nobody has an
// account it asks for nothing: that is the installation's first step, and
// there is nobody yet whose deployment it would open.
func (l lastResort) inviteOwner(ctx context.Context, email string) error {
	installed, err := l.store.HasAccounts(ctx)
	if err != nil {
		return err
	}
	var auth devgate.Authorization
	if installed {
		if auth, err = l.authorize(ctx, panel.OwnerLinkGateAction); err != nil {
			return err
		}
	}
	// The sites configured now, so that the link grants what the lines
	// below say it does. None saved yet leaves it to the moment it is used.
	var sites []string
	value, err := l.store.GetSetting(ctx, panel.KeyBeaconSites, "")
	if err != nil {
		return err
	}
	if saved, ok := value.([]string); ok {
		sites = saved
	}
	token, claim, err := l.store.CreateOwnerClaimFromShell(ctx, auth, email, sites)
	if errors.Is(err, panel.ErrEmailTaken) {
		return errors.New("bu adresin zaten bir hesabı var. Kişi giremiyorsa: panel -recover-account " + email)
	}
	if err != nil {
		return err
	}

	fmt.Printf("\n%s için tek kullanımlık davet bağlantısı:\n\n", claim.Email)
	fmt.Printf("    %s%s\n\n", l.baseURL, web.ClaimPathPrefix+token)
	fmt.Println("Bu bağlantı bir kez çalışır ve yalnız hash'i saklandı — bir daha")
	fmt.Println("gösterilemez. Kullanan kişi parolasını belirler, hesabı oluşur ve")
	if len(claim.Sites) > 0 {
		fmt.Printf("şu sitelerin sahibi olur: %s\n", strings.Join(claim.Sites, ", "))
	} else {
		fmt.Println("o an yapılandırılmış her sitenin sahibi olur.")
	}
	fmt.Printf("Geçerlilik süresi: %s\n", claim.ExpiresAt.Format("2006-01-02 15:04 MST"))
	if installed {
		fmt.Println("Bu işlem denetim kaydına yazıldı. Bütün sitelerin sahibi panelde görür ve geri alabilir.")
	}
	return nil
}

// authorize asks for the developer password and says in words why it was
// not enough.
func (l lastResort) authorize(ctx context.Context, action string) (devgate.Authorization, error) {
	var none devgate.Authorization
	if !l.gate.Configured() {
		return none, errors.New("bu kurulumda geliştirici parolası tanımlı değil. bin/devpass ile üretip " +
			"çıkan satırı panel.toml'a yazın ve komutu yeniden çalıştırın (KURULUM §5.1)")
	}
	password, err := l.ask()
	if err != nil {
		return none, err
	}
	result := l.gate.Verify(ctx, devgate.Request{
		Actions: []string{action}, Password: password,
		Actor: "sunucu kabuğu", ActorKind: string(panel.PrincipalDeveloper),
	})
	switch result.Decision {
	case devgate.DecisionGranted:
		return result.For(action), nil
	case devgate.DecisionNoPassword:
		return none, errors.New("parola yazılmadı")
	case devgate.DecisionWrongPassword:
		return none, errors.New("geliştirici parolası yanlış")
	}
	return none, fmt.Errorf("geliştirici parolası doğrulanamadı (%s)", result.Decision)
}

// askPassword reads the developer password without showing it, or from
// standard input when told to.
func askPassword(fromStdin bool) (string, error) {
	if fromStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("read stdin: %w", err)
		}
		return strings.TrimRight(string(data), "\r\n"), nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("parola sorulacak bir terminal yok; -password-stdin ile verin")
	}
	fmt.Fprint(os.Stderr, "Geliştirici parolası: ")
	typed, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(typed), nil
}
