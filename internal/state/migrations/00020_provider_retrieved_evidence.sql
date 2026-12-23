-- +goose Up
ALTER TABLE evidence DROP CONSTRAINT evidence_kind_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_kind_check CHECK (
  kind IN ('supplied','unverified_model_knowledge','provider_retrieved_unverified')
);

-- +goose Down
UPDATE evidence SET kind='unverified_model_knowledge' WHERE kind='provider_retrieved_unverified';
ALTER TABLE evidence DROP CONSTRAINT evidence_kind_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_kind_check CHECK (
  kind IN ('supplied','unverified_model_knowledge')
);
