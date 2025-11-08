package services

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"

	commonCtx "github.com/alphabatem/common/context"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const SIGNATURE_VERIFICATION_SVC = "signature_verification_svc"

type SignatureVerificationService struct {
	commonCtx.DefaultService
	pb.UnimplementedSignatureVerificationServiceServer
}

func (svc *SignatureVerificationService) Id() string {
	return SIGNATURE_VERIFICATION_SVC
}

func (svc *SignatureVerificationService) Configure(ctx *commonCtx.Context) error {
	return svc.DefaultService.Configure(ctx)
}

func (svc *SignatureVerificationService) Start() error {
	log.Info().Msg("SignatureVerificationService started")
	return nil
}

func (svc *SignatureVerificationService) Shutdown() {
	log.Info().Msg("SignatureVerificationService shutting down")
}

func (svc *SignatureVerificationService) VerifySignature(ctx context.Context, req *pb.VerifySignatureRequest) (*pb.VerifySignatureResponse, error) {
	if req.Message == nil {
		return svc.invalidResponse("message is required")
	}

	if req.Signature == nil {
		return svc.invalidResponse("signature is required")
	}

	messageBytes := req.Message.GetValue()
	if len(messageBytes) == 0 {
		return svc.invalidResponse("message value is empty")
	}

	isValid, reason := svc.verifyUserSignature(req.Signature, messageBytes, req.Address)

	return &pb.VerifySignatureResponse{
		IsValid: &isValid,
		Reason:  reason,
	}, nil
}

func (svc *SignatureVerificationService) verifyUserSignature(userSig *pb.UserSignature, message []byte, expectedAddress *string) (bool, *string) {
	if userSig == nil {
		reason := "signature is nil"
		return false, &reason
	}

	switch sig := userSig.Signature.(type) {
	case *pb.UserSignature_Simple:
		return svc.verifySimpleSignature(sig.Simple, message, expectedAddress)

	case *pb.UserSignature_Multisig:
		return svc.verifyMultisig(sig.Multisig, message, expectedAddress)

	case *pb.UserSignature_Zklogin:
		return svc.verifyZkLogin(sig.Zklogin, message, expectedAddress)

	case *pb.UserSignature_Passkey:
		return svc.verifyPasskey(sig.Passkey, message, expectedAddress)

	default:
		reason := "unsupported signature type"
		return false, &reason
	}
}

func (svc *SignatureVerificationService) verifySimpleSignature(sig *pb.SimpleSignature, message []byte, expectedAddress *string) (bool, *string) {
	if sig == nil || len(sig.Signature) == 0 || len(sig.PublicKey) == 0 {
		reason := "invalid simple signature structure"
		return false, &reason
	}

	scheme := sig.GetScheme()

	switch scheme {
	case pb.SignatureScheme_ED25519:
		return svc.verifyEd25519(sig.PublicKey, sig.Signature, message, expectedAddress)

	case pb.SignatureScheme_SECP256K1:
		reason := "Secp256k1 signature verification not yet implemented"
		return false, &reason

	case pb.SignatureScheme_SECP256R1:
		reason := "Secp256r1 signature verification not yet implemented"
		return false, &reason

	default:
		reason := "unsupported signature scheme"
		return false, &reason
	}
}

func (svc *SignatureVerificationService) verifyEd25519(pubKeyBytes, sigBytes, message []byte, expectedAddress *string) (bool, *string) {
	if len(pubKeyBytes) != ed25519.PublicKeySize {
		reason := "invalid Ed25519 public key size"
		return false, &reason
	}

	if len(sigBytes) != ed25519.SignatureSize {
		reason := "invalid Ed25519 signature size"
		return false, &reason
	}

	pubKey := ed25519.PublicKey(pubKeyBytes)
	valid := ed25519.Verify(pubKey, message, sigBytes)

	if !valid {
		reason := "Ed25519 signature verification failed"
		return false, &reason
	}

	if expectedAddress != nil && *expectedAddress != "" {
		derivedAddress := svc.deriveAddressFromEd25519(pubKey)
		if derivedAddress != *expectedAddress {
			reason := "derived address does not match expected address"
			return false, &reason
		}
	}

	return true, nil
}

func (svc *SignatureVerificationService) verifyMultisig(sig *pb.MultisigAggregatedSignature, message []byte, expectedAddress *string) (bool, *string) {
	if sig == nil || len(sig.Signatures) == 0 {
		reason := "invalid multisig structure"
		return false, &reason
	}

	if sig.Committee == nil || len(sig.Committee.Members) == 0 {
		reason := "multisig committee is required"
		return false, &reason
	}

	validCount := 0
	for i, memberSig := range sig.Signatures {
		if memberSig == nil || len(memberSig.Signature) == 0 {
			continue
		}

		if i >= len(sig.Committee.Members) {
			continue
		}

		member := sig.Committee.Members[i]
		if member == nil || member.PublicKey == nil {
			continue
		}

		pubKeyBytes := member.PublicKey.GetPublicKey()
		if len(pubKeyBytes) == 0 {
			continue
		}

		scheme := memberSig.GetScheme()
		var valid bool

		switch scheme {
		case pb.SignatureScheme_ED25519:
			valid, _ = svc.verifyEd25519(pubKeyBytes, memberSig.Signature, message, nil)
		default:
			continue
		}

		if valid {
			validCount++
		}
	}

	threshold := 1
	if sig.Committee.Threshold != nil {
		threshold = int(*sig.Committee.Threshold)
	}

	if validCount < threshold {
		reason := "insufficient valid signatures for multisig threshold"
		return false, &reason
	}

	return true, nil
}

func (svc *SignatureVerificationService) verifyZkLogin(sig *pb.ZkLoginAuthenticator, message []byte, expectedAddress *string) (bool, *string) {
	reason := "ZkLogin signature verification not yet implemented"
	return false, &reason
}

func (svc *SignatureVerificationService) verifyPasskey(sig *pb.PasskeyAuthenticator, message []byte, expectedAddress *string) (bool, *string) {
	reason := "Passkey signature verification not yet implemented"
	return false, &reason
}

func (svc *SignatureVerificationService) deriveAddressFromEd25519(pubKey ed25519.PublicKey) string {
	addressBytes := append([]byte{0x00}, pubKey...)
	return "0x" + hex.EncodeToString(addressBytes[:32])
}

func (svc *SignatureVerificationService) invalidResponse(reason string) (*pb.VerifySignatureResponse, error) {
	return nil, status.Error(codes.InvalidArgument, reason)
}
