package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"time"

	kms "cloud.google.com/go/kms/apiv1"
	kmspb "cloud.google.com/go/kms/apiv1/kmspb"
)

const KMSKeyVersion = 2

type Service interface {
	Seal(id, provider, secret string) (ciphertext, nonce []byte, err error)
	Open(id, provider string, ciphertext, nonce []byte) (string, error)
	Version() int
}

func (c *Cipher) Version() int { return KeyVersion }

type KMSService struct {
	client  *kms.KeyManagementClient
	keyName string
}

func NewKMS(ctx context.Context, keyName string) (*KMSService, error) {
	if keyName == "" {
		return nil, errors.New("KMS key resource name is required")
	}
	client, err := kms.NewKeyManagementClient(ctx)
	if err != nil {
		return nil, err
	}
	return &KMSService{client: client, keyName: keyName}, nil
}
func (k *KMSService) Close() error { return k.client.Close() }
func (k *KMSService) Version() int { return KMSKeyVersion }
func (k *KMSService) Seal(id, provider, secret string) ([]byte, []byte, error) {
	aadValue := aad(id, provider)
	digest := sha256.Sum256(aadValue)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	response, err := k.client.Encrypt(ctx, &kmspb.EncryptRequest{Name: k.keyName, Plaintext: []byte(secret), AdditionalAuthenticatedData: aadValue})
	if err != nil {
		return nil, nil, err
	}
	return response.Ciphertext, append([]byte(nil), digest[:16]...), nil
}
func (k *KMSService) Open(id, provider string, ciphertext, nonce []byte) (string, error) {
	aadValue := aad(id, provider)
	digest := sha256.Sum256(aadValue)
	if len(nonce) != 16 || !bytes.Equal(nonce, digest[:16]) {
		return "", errors.New("credential authentication failed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	response, err := k.client.Decrypt(ctx, &kmspb.DecryptRequest{Name: k.keyName, Ciphertext: ciphertext, AdditionalAuthenticatedData: aadValue})
	if err != nil {
		return "", errors.New("credential authentication failed")
	}
	return string(response.Plaintext), nil
}
