package genderize

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes genderize as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/genderize-cli/genderize"
//
// The init below registers it; the host then dereferences genderize:// URIs by
// routing to the operations Register installs. The same Domain also builds the
// standalone genderize binary (see cli.NewApp), so the binary and a host share
// one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the genderize driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "genderize",
		Hosts:  []string{"api.genderize.io", "genderize.io"},
		Identity: kit.Identity{
			Binary: "genderize",
			Short:  "Predict gender from a first name.",
			Long: `genderize predicts the gender of a person based on their first name.

It calls the free Genderize.io API (no key required) and prints a JSON record
with the predicted gender, probability, sample count, and name. Pass --country
to narrow the prediction to a specific country (ISO alpha-2 code). Use the
batch sub-command to predict up to 10 names in one request.`,
			Site: "genderize.io",
			Repo: "https://github.com/tamnd/genderize-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:     "predict",
		Group:    "read",
		Single:   true,
		Summary:  "Predict gender for a first name",
		URIType:  "name",
		Resolver: true,
		Args:     []kit.Arg{{Name: "name", Help: "first name to look up"}},
	}, predictGender)

	kit.Handle(app, kit.OpMeta{
		Name:    "batch",
		Group:   "read",
		List:    true,
		Summary: "Predict gender for multiple names",
		URIType: "name",
		Args:    []kit.Arg{{Name: "names", Help: "first names to look up", Variadic: true}},
	}, batchGender)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type predictInput struct {
	Name    string  `kit:"arg"  help:"first name to look up"`
	Country string  `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client `kit:"inject"`
}

type batchInput struct {
	Names   []string `kit:"arg"  help:"first names to look up"`
	Country string   `kit:"flag" help:"ISO alpha-2 country code (e.g. US)"`
	Client  *Client  `kit:"inject"`
}

// --- handlers ---

func predictGender(ctx context.Context, in predictInput, emit func(*Prediction) error) error {
	p, err := in.Client.Predict(ctx, in.Name, in.Country)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func batchGender(ctx context.Context, in batchInput, emit func(*Prediction) error) error {
	ps, err := in.Client.Batch(ctx, in.Names, in.Country)
	if err != nil {
		return mapErr(err)
	}
	for i := range ps {
		if err := emit(&ps[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = namePart(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized genderize reference: %q", input)
	}
	return "name", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "name" {
		return "", errs.Usage("genderize has no resource type %q", uriType)
	}
	return "https://api.genderize.io?name=" + url.QueryEscape(id), nil
}

// --- helpers ---

// namePart extracts the first name from any accepted input.
func namePart(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil {
		switch u.Scheme {
		case "http", "https":
			if n := u.Query().Get("name"); n != "" {
				return n
			}
		case "genderize":
			return strings.Trim(u.Path, "/")
		}
	}
	return strings.Trim(input, "/")
}

func mapErr(err error) error {
	return err
}
