package gorf_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/go-gorf/gorf"
)

type shopSettings struct {
	Currency string        `env:"SHOP_CURRENCY" default:"EUR"`
	APIKey   string        `env:"SHOP_API_KEY,required"`
	Timeout  time.Duration `env:"SHOP_TIMEOUT" default:"5s"`
	Debug    bool          `env:"SHOP_DEBUG"`
	PageSize int           `env:"SHOP_PAGE_SIZE"`
	Rate     float64       `env:"SHOP_RATE"`
	Workers  uint8         `env:"SHOP_WORKERS"`
	Untagged string
}

type mailSettings struct{ From string }

func TestAnAppReadsItsOwnSettingsByType(t *testing.T) {
	var seen shopSettings
	app := &gorf.BaseApp{Title: "shop", SetupFunc: func(p *gorf.Project) error {
		seen = gorf.MustSettingsOf[shopSettings](p)
		return nil
	}}
	p, err := gorf.New(gorf.Settings{Custom: []any{shopSettings{Currency: "SEK"}, mailSettings{From: "shop@example.com"}}}, app)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Currency != "SEK" {
		t.Errorf("in Setup the app saw %+v", seen)
	}
	if mail, ok := gorf.SettingsOf[mailSettings](p); !ok || mail.From != "shop@example.com" {
		t.Errorf("got %+v, %v", mail, ok)
	}
	if _, ok := gorf.SettingsOf[string](p); ok {
		t.Error("settings that were never given were found")
	}
}

func TestMissingSettingsStopAnAppThatNeedsThem(t *testing.T) {
	p, err := gorf.New(gorf.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if message, _ := recover().(string); !strings.Contains(message, "shopSettings") {
			t.Errorf("the panic does not name the type: %q", message)
		}
	}()
	gorf.MustSettingsOf[shopSettings](p)
}

func TestCustomSettingsAreOneOfEachType(t *testing.T) {
	if _, err := gorf.New(gorf.Settings{Custom: []any{shopSettings{}, shopSettings{}}}); err == nil {
		t.Error("two values of one type were accepted")
	}
	if _, err := gorf.New(gorf.Settings{Custom: []any{nil}}); err == nil {
		t.Error("a nil value was accepted")
	}
}

func TestLoadEnv(t *testing.T) {
	t.Setenv("SHOP_API_KEY", "k-123")
	t.Setenv("SHOP_TIMEOUT", "90s")
	t.Setenv("SHOP_DEBUG", "true")
	t.Setenv("SHOP_PAGE_SIZE", "40")
	t.Setenv("SHOP_RATE", "0.25")
	t.Setenv("SHOP_WORKERS", "8")
	got := shopSettings{Untagged: "kept"}
	if err := gorf.LoadEnv(&got); err != nil {
		t.Fatal(err)
	}
	want := shopSettings{Currency: "EUR", APIKey: "k-123", Timeout: 90 * time.Second, Debug: true, PageSize: 40, Rate: 0.25, Workers: 8, Untagged: "kept"}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestLoadEnvReportsEverythingThatIsWrong(t *testing.T) {
	t.Setenv("SHOP_API_KEY", "")
	t.Setenv("SHOP_TIMEOUT", "soon")
	t.Setenv("SHOP_DEBUG", "perhaps")
	t.Setenv("SHOP_WORKERS", "999")
	var got shopSettings
	err := gorf.LoadEnv(&got)
	if err == nil {
		t.Fatal("no error")
	}
	for _, name := range []string{"SHOP_API_KEY is required", "SHOP_TIMEOUT", "SHOP_DEBUG", "SHOP_WORKERS"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the error does not mention %s: %v", name, err)
		}
	}
	for _, value := range []string{"soon", "perhaps", "999"} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("the error repeats the value %q, which may be a secret", value)
		}
	}

	if err := gorf.LoadEnv(got); err == nil {
		t.Error("a struct that is not a pointer was accepted")
	}
	var odd struct {
		List []string `env:"SHOP_LIST" default:"a,b"`
	}
	if err := gorf.LoadEnv(&odd); err == nil {
		t.Error("a field of a type that cannot be read was accepted")
	}
}

// The apps are settings, as INSTALLED_APPS are in Django; those given to
// New beside them come after.
func TestTheAppsAreInTheSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := func(name string) gorf.App { return &gorf.BaseApp{Title: name} }
	settings := gorf.Settings{Apps: []gorf.App{app("users"), app("todos")}}
	p, err := gorf.New(settings, app("admin"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range p.Apps() {
		names = append(names, a.Name())
	}
	if got := strings.Join(names, " "); got != "users todos admin" {
		t.Errorf("the apps are %q", got)
	}
	if len(settings.Apps) != 2 {
		t.Errorf("the settings were changed: %d apps", len(settings.Apps))
	}
}

// Where a project listens is GORF_ADDR, unless the settings say.
func TestWhereAProjectListens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	listens := func(settings gorf.Settings) string {
		p, err := gorf.New(settings)
		if err != nil {
			t.Fatal(err)
		}
		return p.Settings().Addr
	}
	if got := listens(gorf.Settings{}); got != ":8080" {
		t.Errorf("with nothing said: %q", got)
	}
	t.Setenv(gorf.EnvAddr, "localhost:9000")
	if got := listens(gorf.Settings{}); got != "localhost:9000" {
		t.Errorf("with GORF_ADDR: %q", got)
	}
	if got := listens(gorf.Settings{Addr: ":7000"}); got != ":7000" {
		t.Errorf("with both: %q", got)
	}
}
