package pool

import (
	"context"
	"log/slog"
	"time"

	cognitosrp "github.com/alexrudd/cognito-srp/v4"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/this2api/this2api/internal/config"
)

type TokenResult struct {
	IDToken      string
	AccessToken  string
	RefreshToken string
}

// Login performs Cognito SRP authentication and returns tokens.
func Login(email, password string) (*TokenResult, error) {
	cfg := config.C.ThisOrThis
	csrp, err := cognitosrp.NewCognitoSRP(email, password, cfg.CognitoPoolID, cfg.CognitoClientID, nil)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.CognitoRegion),
		awsconfig.WithCredentialsProvider(aws.AnonymousCredentials{}),
	)
	if err != nil {
		return nil, err
	}

	svc := cip.NewFromConfig(awsCfg)

	resp, err := svc.InitiateAuth(ctx, &cip.InitiateAuthInput{
		AuthFlow:       types.AuthFlowTypeUserSrpAuth,
		ClientId:       aws.String(csrp.GetClientId()),
		AuthParameters: csrp.GetAuthParams(),
	})
	if err != nil {
		return nil, err
	}

	if resp.ChallengeName == types.ChallengeNameTypePasswordVerifier {
		challengeResponses, err := csrp.PasswordVerifierChallenge(resp.ChallengeParameters, time.Now())
		if err != nil {
			return nil, err
		}

		authResp, err := svc.RespondToAuthChallenge(ctx, &cip.RespondToAuthChallengeInput{
			ChallengeName:      types.ChallengeNameTypePasswordVerifier,
			ChallengeResponses: challengeResponses,
			ClientId:           aws.String(csrp.GetClientId()),
		})
		if err != nil {
			return nil, err
		}

		result := &TokenResult{
			IDToken:     aws.ToString(authResp.AuthenticationResult.IdToken),
			AccessToken: aws.ToString(authResp.AuthenticationResult.AccessToken),
		}
		if authResp.AuthenticationResult.RefreshToken != nil {
			result.RefreshToken = aws.ToString(authResp.AuthenticationResult.RefreshToken)
		}

		slog.Info("cognito login success", "email", email)
		return result, nil
	}

	return nil, err
}

// RefreshWithToken uses a refresh token to obtain new id/access tokens.
func RefreshWithToken(refreshToken string) (*TokenResult, error) {
	cfg := config.C.ThisOrThis

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.CognitoRegion),
		awsconfig.WithCredentialsProvider(aws.AnonymousCredentials{}),
	)
	if err != nil {
		return nil, err
	}

	svc := cip.NewFromConfig(awsCfg)

	resp, err := svc.InitiateAuth(ctx, &cip.InitiateAuthInput{
		AuthFlow: types.AuthFlowTypeRefreshTokenAuth,
		ClientId: aws.String(cfg.CognitoClientID),
		AuthParameters: map[string]string{
			"REFRESH_TOKEN": refreshToken,
		},
	})
	if err != nil {
		return nil, err
	}

	result := &TokenResult{
		IDToken:      aws.ToString(resp.AuthenticationResult.IdToken),
		AccessToken:  aws.ToString(resp.AuthenticationResult.AccessToken),
		RefreshToken: refreshToken, // refresh token stays the same
	}
	return result, nil
}
