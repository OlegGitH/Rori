-- +goose Up
ALTER TABLE provider_credentials ADD CONSTRAINT credential_payload_by_status CHECK (
 (status = 'active' AND ciphertext IS NOT NULL AND nonce IS NOT NULL)
 OR (status = 'revoked' AND ciphertext IS NULL AND nonce IS NULL)
);

-- +goose Down
ALTER TABLE provider_credentials DROP CONSTRAINT credential_payload_by_status;
