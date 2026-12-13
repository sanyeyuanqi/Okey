package awsregionauth

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
)

const fixtureARN = "arn:aws:iam::123456789012:user/team/bedrock-test"

type fakeIAM struct {
	t     *testing.T
	arn   string
	fail  bool
	pages int
}

func (f *fakeIAM) GetUser(ctx context.Context, in *iam.GetUserInput, _ ...func(*iam.Options)) (*iam.GetUserOutput, error) {
	if aws.ToString(in.UserName) != "bedrock-test" {
		f.t.Fatal("checked an unbound user")
	}
	return &iam.GetUserOutput{User: &types.User{Arn: aws.String(f.arn)}}, nil
}
func (f *fakeIAM) ListAccessKeys(ctx context.Context, in *iam.ListAccessKeysInput, _ ...func(*iam.Options)) (*iam.ListAccessKeysOutput, error) {
	if aws.ToString(in.UserName) != "bedrock-test" {
		f.t.Fatal("listed keys outside the bound user")
	}
	f.pages++
	if f.fail {
		return nil, errors.New("internal SDK details")
	}
	if in.Marker == nil {
		return &iam.ListAccessKeysOutput{
			AccessKeyMetadata: []types.AccessKeyMetadata{
				{UserName: in.UserName, AccessKeyId: aws.String("disabled"), Status: types.StatusTypeInactive},
				{UserName: aws.String("other"), AccessKeyId: aws.String("foreign"), Status: types.StatusTypeActive},
				{UserName: in.UserName, AccessKeyId: aws.String("active-1"), Status: types.StatusTypeActive},
			},
			IsTruncated: true, Marker: aws.String("page2"),
		}, nil
	}
	return &iam.ListAccessKeysOutput{AccessKeyMetadata: []types.AccessKeyMetadata{{UserName: in.UserName, AccessKeyId: aws.String("active-2"), Status: types.StatusTypeActive}}}, nil
}

func TestOnlyActiveKeysFromRegisteredUserPass(t *testing.T) {
	for _, tc := range []struct {
		name, arn string
		ids       []string
		fail      bool
		want      error
		pages     int
	}{
		{"all pages", fixtureARN, []string{"active-1", "active-2", "active-1"}, false, nil, 2},
		{"first page", fixtureARN, []string{"active-1"}, false, nil, 1},
		{"inactive", fixtureARN, []string{"active-1", "disabled"}, false, ErrUnverified, 2},
		{"other user", fixtureARN, []string{"foreign"}, false, ErrUnverified, 2},
		{"unlisted", fixtureARN, []string{"not-owned"}, false, ErrUnverified, 2},
		{"changed path", "arn:aws:iam::123456789012:user/other/bedrock-test", []string{"active-1"}, false, ErrUnverified, 0},
		{"masked upstream failure", fixtureARN, []string{"active-1"}, true, ErrUnavailable, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeIAM{t: t, arn: tc.arn, fail: tc.fail}
			if err := verifyActiveKeys(context.Background(), f, "bedrock-test", fixtureARN, tc.ids); err != tc.want || f.pages != tc.pages {
				t.Fatalf("unexpected result %v, pages %d", err, f.pages)
			}
		})
	}
}

func TestVerifyRejectsMissingOrInvalidOperatorBindings(t *testing.T) {
	for _, tc := range []struct {
		config string
		user   int64
		err    error
	}{
		{"{}", 8, ErrUnverified},
		{`{"7":{"roleArn":"not-a-role","externalId":"external","userArn":"` + fixtureARN + `"}}`, 7, ErrUnavailable},
		{`{"7":{"roleArn":"arn:aws:iam::999999999999:role/verify","externalId":"external","userArn":"` + fixtureARN + `"}}`, 7, ErrUnavailable},
		{"missing", 7, ErrUnavailable},
	} {
		t.Setenv(bindingsEnv, tc.config)
		if err := Verify(context.Background(), tc.user, []string{"example"}); err != tc.err {
			t.Fatalf("got %v, want %v", err, tc.err)
		}
	}
	valid := binding{RoleARN: "arn:aws:iam::123456789012:role/team/verify", ExternalID: "supplier-7", UserARN: fixtureARN}
	region, name, err := bindingDetails(valid)
	if err != nil || region != "us-east-1" || name != "bedrock-test" {
		t.Fatalf("valid binding failed: %s %s %v", region, name, err)
	}
}
