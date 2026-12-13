package channels

import (
	"slices"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestDeploymentRegions(t *testing.T) {
	for _, test := range []struct {
		name       string
		typ        int
		aws, other string
		want       []string
	}{
		{"frozen AWS region", typeAWS, "eu-west-1", "ignored", []string{"eu-west-1"}},
		{"AWS ignores untrusted other", typeAWS, "", "eu-west-1", nil},
		{"invalid AWS", typeAWS, "https://bedrock-runtime.us-west-1.amazonaws.com", "", nil},
		{"Vertex bare", typeVertex, "", " asia-southeast1 ", []string{"asia-southeast1"}},
		{"Vertex map", models.ChannelTypeVertexClaude, "", `{"default":"us-east5","claude-a":"global","claude-b":"us-east5","claude-c":"europe-southwest1"}`, []string{"europe-southwest1", "global", "us-east5"}},
		{"malformed", typeVertex, "", `{"default":"us-east5"`, nil},
		{"unknown map shape", typeVertex, "", `{"default":{"region":"us-east5"}}`, nil},
		{"credential payload", typeVertex, "", `{"project_id":"my-project1","private_key":"private-fixture"}`, nil},
		{"unknown geographic prefix", typeVertex, "", "project-private1", nil},
		{"unrelated provider", typeOpenAI, "us-east-1", "us-east5", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			sp := Spec{ChannelInput: newapi.ChannelInput{Type: test.typ, Extra: newapi.Extra{Other: test.other}}, AWSRegion: test.aws}
			if got := deploymentRegions(sp); !slices.Equal(got, test.want) {
				t.Errorf("regions = %v, want %v", got, test.want)
			}
		})
	}
}
