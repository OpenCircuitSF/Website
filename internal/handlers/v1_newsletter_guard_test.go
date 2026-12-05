package handlers

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
	"github.com/brennanMKE/OpenCircuitSF/internal/apitokens"
	"github.com/brennanMKE/OpenCircuitSF/internal/mailing"
)

// #0772 criterion 4: no v1 operation or MCP tool may send, schedule,
// test-send, approve or delete a campaign, or change its status. These
// guards need no database.
//
// What they cannot see: a package-level variable or a closure capturing a
// wider store from outside V1Deps, or a runtime type assertion from the
// narrow campaignDraftStore to *mailing.CampaignStore. The registry check
// (TestV1NewsletterOperationsAreDraftOnly) bounds the first two by
// operation name; the third would be a deliberate act in review-visible
// code.

// The send-path method shapes a type reachable from V1Deps must not have.
type (
	campaignSender interface {
		Send(context.Context, int64, time.Time) (mailing.Campaign, error)
	}
	campaignCanceler interface {
		Cancel(context.Context, int64) (mailing.Campaign, error)
	}
	campaignResumer interface {
		Resume(context.Context, int64, time.Time) (mailing.Campaign, error)
	}
	campaignTestSentMarker interface {
		MarkTestSent(context.Context, int64, time.Time) (mailing.Campaign, error)
	}
)

var campaignSendIfaces = []reflect.Type{
	reflect.TypeFor[campaignSender](),
	reflect.TypeFor[campaignCanceler](),
	reflect.TypeFor[campaignResumer](),
	reflect.TypeFor[campaignTestSentMarker](),
}

var campaignSendTypes = []reflect.Type{
	reflect.TypeFor[*mailing.CampaignStore](),
	reflect.TypeFor[*mailing.SendStore](),
	reflect.TypeFor[*AdminCampaignsHandler](),
	reflect.TypeFor[*AdminCampaignPreviewHandler](),
	reflect.TypeFor[*AdminCampaignArchiveHandler](),
}

const projectPkgPrefix = "github.com/brennanMKE/OpenCircuitSF/"

// campaignSendReach walks the type graph from root (struct fields,
// unexported included, and pointer, slice, array and map elements) and
// returns the path to every type that is a known send-path type or has a
// send-path method. It descends only into this project's types but checks
// every type it sees.
func campaignSendReach(root reflect.Type) []string {
	var hits []string
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type, path string)
	hit := func(t reflect.Type) bool {
		if slices.Contains(campaignSendTypes, t) {
			return true
		}
		for _, i := range campaignSendIfaces {
			if t.Implements(i) {
				return true
			}
			// A value-receiver method is in *T's method set too (AGENTS.md
			// §8, the #0337 entry); check both forms.
			if t.Kind() != reflect.Interface && t.Kind() != reflect.Pointer && reflect.PointerTo(t).Implements(i) {
				return true
			}
		}
		return false
	}
	walk = func(t reflect.Type, path string) {
		if seen[t] {
			return
		}
		seen[t] = true
		if hit(t) {
			hits = append(hits, path+" ("+t.String()+")")
			return
		}
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(t.Elem(), path+"[elem]")
		case reflect.Map:
			walk(t.Key(), path+"[key]")
			walk(t.Elem(), path+"[value]")
		case reflect.Struct:
			if t.Name() != "" && !strings.HasPrefix(t.PkgPath(), projectPkgPrefix) {
				return
			}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				walk(f.Type, path+"."+f.Name)
			}
		}
	}
	walk(root, root.String())
	return hits
}

func TestCampaignDraftStoreHasNoSendMethods(t *testing.T) {
	typ := reflect.TypeFor[campaignDraftStore]()
	var got []string
	for i := 0; i < typ.NumMethod(); i++ {
		got = append(got, typ.Method(i).Name)
	}
	want := []string{"Create", "GetByID", "List", "Update"}
	if !slices.Equal(got, want) {
		t.Errorf("campaignDraftStore methods = %v, want exactly %v: the v1 draft operations must not reach a send path", got, want)
	}
}

func TestV1DepsCannotReachCampaignSendPath(t *testing.T) {
	if hits := campaignSendReach(reflect.TypeFor[V1Deps]()); len(hits) > 0 {
		t.Errorf("V1Deps reaches a campaign send path:\n  %s", strings.Join(hits, "\n  "))
	}
}

// TestCampaignSendReachDetects is the non-circular proof the walker sees
// what it guards against: change the input and its result changes.
func TestCampaignSendReachDetects(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeFor[struct{ S campaignStore }](),
		reflect.TypeFor[struct{ H *AdminCampaignsHandler }](),
		reflect.TypeFor[struct{ P *mailing.SendStore }](),
		reflect.TypeFor[struct {
			X struct{ Y *mailing.CampaignStore }
		}](),
	} {
		if len(campaignSendReach(typ)) == 0 {
			t.Errorf("campaignSendReach(%s) found nothing, want a hit", typ)
		}
	}
	if hits := campaignSendReach(reflect.TypeFor[struct{ D *CampaignDrafts }]()); len(hits) > 0 {
		t.Errorf("campaignSendReach(CampaignDrafts) = %v, want none", hits)
	}
}

func TestV1NewsletterOperationsAreDraftOnly(t *testing.T) {
	reg := BuildV1Registry(api.Config{Version: "x"}, V1Deps{})
	want := []string{"list_newsletter_campaigns", "get_newsletter_campaign", "create_newsletter_draft", "update_newsletter_draft"}
	var scoped []string
	for _, op := range reg.Operations() {
		if op.Scope == apitokens.ScopeNewsletterRead || op.Scope == apitokens.ScopeNewsletterWrite {
			scoped = append(scoped, op.Name)
			if op.Destructive || op.PublicEffect != "" {
				t.Errorf("%s: Destructive=%v PublicEffect=%q, want neither", op.Name, op.Destructive, op.PublicEffect)
			}
		}
		if (strings.Contains(op.Name, "campaign") || strings.Contains(op.Name, "newsletter")) && !slices.Contains(want, op.Name) {
			t.Errorf("operation %q names a campaign or newsletter but is not one of the four draft operations (#0772: sending stays in the admin)", op.Name)
		}
	}
	slices.Sort(scoped)
	sortedWant := slices.Clone(want)
	slices.Sort(sortedWant)
	if !slices.Equal(scoped, sortedWant) {
		t.Errorf("newsletter-scoped operations = %v, want %v", scoped, sortedWant)
	}
}
