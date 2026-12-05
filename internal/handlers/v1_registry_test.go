package handlers

import (
	"slices"
	"testing"

	"github.com/brennanMKE/OpenCircuitSF/internal/api"
)

// TestBuildV1RegistryListsOperations (#0675): the one list of v1
// operations, built with nil stores (building never touches a store).
func TestBuildV1RegistryListsOperations(t *testing.T) {
	reg := BuildV1Registry(api.Config{Version: "x"}, V1Deps{})
	var names []string
	for _, op := range reg.Operations() {
		names = append(names, op.Name)
	}
	want := []string{"whoami", "token_probe", "get_engagement",
		"list_guides", "get_guide", "list_guide_posts", "create_guide_posts", "update_guide_post",
		"schedule_guide_post", "unschedule_guide_post", "send_guide_post", "post_guide_again",
		"delete_guide_post", "guide_posts_overview", "list_channels",
		"list_standalone_posts", "create_standalone_posts", "update_standalone_post", "schedule_standalone_post",
		"unschedule_standalone_post", "send_standalone_post", "delete_standalone_post",
		"list_events", "get_event", "create_event", "update_event", "publish_event", "unpublish_event",
		"cancel_event", "duplicate_event", "list_venues", "list_event_types", "list_interests",
		"event_coverage", "list_cadence_rules", "set_cadence_rule",
		"list_outreach", "get_event_outreach", "outreach_connections_status",
		"start_event_outreach", "create_outreach_post", "update_outreach_post", "delete_outreach_post",
		"reset_event_outreach", "draft_event_outreach", "prepare_outreach_post", "ensure_outreach_hand_links",
		"list_event_listing_links", "ensure_event_listing_link",
		"schedule_outreach_wave", "unschedule_outreach_wave", "send_outreach_post", "mark_outreach_post_posted",
		"unmark_outreach_post_posted", "takedown_outreach_post",
		"get_outreach_results", "outreach_results_summary", "outreach_timeline", "outreach_luma",
		"list_outreach_locations", "create_outreach_location", "update_outreach_location", "delete_outreach_location",
		"get_post_performance",
		"get_subscriber_summary",
		"get_subscriber_growth",
		"list_newsletter_campaigns",
		"get_newsletter_campaign",
		"create_newsletter_draft",
		"update_newsletter_draft",
		"list_flyers", "get_flyer", "create_flyer", "update_flyer", "set_flyer_locations", "generate_flyer",
		"set_flyer_link_put_up", "delete_flyer",
		"create_media_upload", "list_media"}
	if !slices.Equal(names, want) {
		t.Fatalf("operations %v, want %v", names, want)
	}
}
