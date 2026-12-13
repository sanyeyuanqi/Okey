// Package awsregionauth checks uploaded Bedrock access key IDs against the
// active keys of the IAM user the operator registered for that supplier.
package awsregionauth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go/logging"
)

const bindingsEnv = "NASUB_AWS_SUPPLIER_IAM_BINDINGS"

var (
	ErrUnavailable = errors.New("AWS 归属校验暂不可用，请联系管理员检查授权配置")
	ErrUnverified  = errors.New("AWS 密钥未通过当前供应商的 IAM 归属校验")
	accountID      = regexp.MustCompile(`^[0-9]{12}$`)
	iamName        = regexp.MustCompile(`^[a-zA-Z0-9_+=,.@-]{1,64}$`)
	externalID     = regexp.MustCompile(`^[a-zA-Z0-9_+=,.@:/-]+$`)
)

type binding struct {
	RoleARN    string `json:"roleArn"`
	UserARN    string `json:"userArn"`
	ExternalID string `json:"externalId"`
}

func parseIAMResource(value, prefix string) (arn.ARN, string, bool) {
	resource, err := arn.Parse(value)
	name := resource.Resource[strings.LastIndexByte(resource.Resource, '/')+1:]
	valid := err == nil && resource.Service == "iam" && resource.Region == "" &&
		accountID.MatchString(resource.AccountID) && strings.HasPrefix(resource.Resource, prefix) && iamName.MatchString(name)
	return resource, name, valid
}

func bindingDetails(b binding) (region, userName string, err error) {
	role, _, roleOK := parseIAMResource(b.RoleARN, "role/")
	user, userName, userOK := parseIAMResource(b.UserARN, "user/")
	if !roleOK || !userOK || user.Partition != role.Partition || user.AccountID != role.AccountID {
		return "", "", ErrUnavailable
	}
	if len(b.ExternalID) < 2 || len(b.ExternalID) > 1224 || !externalID.MatchString(b.ExternalID) {
		return "", "", ErrUnavailable
	}
	switch user.Partition {
	case "aws":
		region = "us-east-1"
	case "aws-cn":
		region = "cn-north-1"
	case "aws-us-gov":
		region = "us-gov-west-1"
	default:
		return "", "", ErrUnavailable
	}
	return region, userName, nil
}

// Verify accepts only access key IDs. AWS authorization calls always use the
// server identity and the role registered for this local supplier.
func Verify(ctx context.Context, userID int64, accessIDs []string) error {
	if userID <= 0 || len(accessIDs) == 0 {
		return ErrUnverified
	}
	var bindings map[string]binding
	if err := json.Unmarshal([]byte(os.Getenv(bindingsEnv)), &bindings); err != nil || bindings == nil {
		return ErrUnavailable
	}
	b, ok := bindings[strconv.FormatInt(userID, 10)]
	if !ok {
		return ErrUnverified
	}
	region, userName, err := bindingDetails(b)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region), config.WithRetryMaxAttempts(2), config.WithLogger(logging.Nop{}))
	if err != nil {
		return ErrUnavailable
	}
	roleCreds := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), b.RoleARN, func(opts *stscreds.AssumeRoleOptions) {
		opts.ExternalID = aws.String(b.ExternalID)
		opts.RoleSessionName = "nasub-verify-" + strconv.FormatInt(userID, 10)
	})
	cfg.Credentials = aws.NewCredentialsCache(roleCreds)
	return verifyActiveKeys(ctx, iam.NewFromConfig(cfg), userName, b.UserARN, accessIDs)
}

type userKeyReader interface {
	iam.ListAccessKeysAPIClient
	GetUser(context.Context, *iam.GetUserInput, ...func(*iam.Options)) (*iam.GetUserOutput, error)
}

func verifyActiveKeys(ctx context.Context, client userKeyReader, userName, userARN string, ids []string) error {
	user, err := client.GetUser(ctx, &iam.GetUserInput{UserName: &userName})
	if err != nil {
		return ErrUnavailable
	}
	if user.User == nil || aws.ToString(user.User.Arn) != userARN {
		return ErrUnverified
	}
	pending := make(map[string]bool, len(ids))
	for _, id := range ids {
		pending[id] = true
	}
	pages := iam.NewListAccessKeysPaginator(client, &iam.ListAccessKeysInput{UserName: &userName}, func(o *iam.ListAccessKeysPaginatorOptions) { o.StopOnDuplicateToken = true })
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return ErrUnavailable
		}
		for _, key := range page.AccessKeyMetadata {
			if key.Status == types.StatusTypeActive && aws.ToString(key.UserName) == userName && key.AccessKeyId != nil && *key.AccessKeyId != "" {
				delete(pending, *key.AccessKeyId)
			}
		}
		if len(pending) == 0 {
			return nil
		}
	}
	return ErrUnverified
}
