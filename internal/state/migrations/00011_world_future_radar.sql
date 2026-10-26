-- +goose Up
CREATE TABLE radar_domains (
 slug text PRIMARY KEY,
 name text NOT NULL UNIQUE,
 direction text NOT NULL CHECK (direction IN ('strongly_strengthening','strengthening','stable','weakening','strongly_weakening','newly_emerging','invalidated','resolved')),
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 impact smallint NOT NULL CHECK (impact BETWEEN 0 AND 100),
 velocity smallint NOT NULL CHECK (velocity BETWEEN 0 AND 100),
 most_important_change text NOT NULL,
 sort_order integer NOT NULL DEFAULT 0,
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE radar_sources (
 id text PRIMARY KEY,
 publisher text NOT NULL,
 url text NOT NULL UNIQUE,
 headline text NOT NULL,
 author text NOT NULL DEFAULT '',
 publication_date date NOT NULL,
 retrieved_at timestamptz NOT NULL,
 source_type text NOT NULL CHECK (source_type IN ('government','regulator','research','company','court','statistics','international','reporting','analysis','social')),
 credibility_class text NOT NULL CHECK (credibility_class IN ('level_1','level_2','level_3','level_4')),
 primary_or_secondary text NOT NULL CHECK (primary_or_secondary IN ('primary','secondary')),
 independence_group text NOT NULL,
 archive_hash text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE radar_events (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('EVT', number)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 title text NOT NULL,
 summary text NOT NULL,
 fact_summary text NOT NULL,
 analysis text NOT NULL,
 domain text NOT NULL REFERENCES radar_domains(slug),
 subdomain text NOT NULL DEFAULT '',
 event_type text NOT NULL,
 start_date date NOT NULL,
 end_date date,
 status text NOT NULL CHECK (status IN ('active','developing','resolved','invalidated')),
 classification text NOT NULL CHECK (classification IN ('FACT','REPORTED_CLAIM','ANALYSIS','FORECAST','UNCERTAIN')),
 countries text[] NOT NULL DEFAULT '{}',
 companies text[] NOT NULL DEFAULT '{}',
 organizations text[] NOT NULL DEFAULT '{}',
 technologies text[] NOT NULL DEFAULT '{}',
 importance_score smallint NOT NULL CHECK (importance_score BETWEEN 0 AND 100),
 novelty_score smallint NOT NULL CHECK (novelty_score BETWEEN 0 AND 100),
 systemic_impact_score smallint NOT NULL CHECK (systemic_impact_score BETWEEN 0 AND 100),
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 unknowns text[] NOT NULL DEFAULT '{}',
 watch_next text[] NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE TABLE radar_event_sources (
 event_id text NOT NULL REFERENCES radar_events ON DELETE CASCADE,
 source_id text NOT NULL REFERENCES radar_sources,
 quoted_fact text NOT NULL,
 PRIMARY KEY(event_id,source_id)
);

CREATE TABLE radar_entities (
 id text PRIMARY KEY,
 name text NOT NULL,
 entity_type text NOT NULL CHECK (entity_type IN ('country','company','organization','person','technology','resource')),
 slug text NOT NULL UNIQUE
);

CREATE TABLE radar_event_entities (
 event_id text NOT NULL REFERENCES radar_events ON DELETE CASCADE,
 entity_id text NOT NULL REFERENCES radar_entities,
 relationship text NOT NULL DEFAULT 'participant',
 PRIMARY KEY(event_id,entity_id)
);

CREATE TABLE radar_signals (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('SIG', number)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 title text NOT NULL,
 description text NOT NULL,
 domain text NOT NULL REFERENCES radar_domains(slug),
 strength smallint NOT NULL CHECK (strength BETWEEN 0 AND 100),
 direction text NOT NULL CHECK (direction IN ('strengthening','stable','weakening','newly_emerging')),
 novelty smallint NOT NULL CHECK (novelty BETWEEN 0 AND 100),
 historical_similarity smallint NOT NULL CHECK (historical_similarity BETWEEN 0 AND 100),
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 first_detected date NOT NULL,
 last_updated timestamptz NOT NULL
);

CREATE TABLE radar_signal_events (
 signal_id text NOT NULL REFERENCES radar_signals ON DELETE CASCADE,
 event_id text NOT NULL REFERENCES radar_events,
 PRIMARY KEY(signal_id,event_id)
);

CREATE TABLE radar_trends (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('TRD', number)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 title text NOT NULL,
 description text NOT NULL,
 domain text NOT NULL REFERENCES radar_domains(slug),
 status text NOT NULL CHECK (status IN ('emerging','active','stable','weakening','resolved')),
 velocity smallint NOT NULL CHECK (velocity BETWEEN 0 AND 100),
 evidence_strength smallint NOT NULL CHECK (evidence_strength BETWEEN 0 AND 100),
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 time_horizon text NOT NULL CHECK (time_horizon IN ('near','medium','long')),
 updated_at timestamptz NOT NULL
);

CREATE TABLE radar_trend_signals (
 trend_id text NOT NULL REFERENCES radar_trends ON DELETE CASCADE,
 signal_id text NOT NULL REFERENCES radar_signals,
 PRIMARY KEY(trend_id,signal_id)
);

CREATE TABLE radar_forecasts (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('FRC', number)) STORED UNIQUE,
 slug text NOT NULL UNIQUE,
 title text NOT NULL,
 statement text NOT NULL,
 domain text NOT NULL REFERENCES radar_domains(slug),
 time_horizon text NOT NULL CHECK (time_horizon IN ('near','medium','long')),
 target_date date NOT NULL,
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 status text NOT NULL CHECK (status IN ('new','strengthening','strongly_strengthening','stable','weakening','strongly_weakening','invalidated','confirmed','resolved','expired','uncertain')),
 impact smallint NOT NULL CHECK (impact BETWEEN 0 AND 100),
 assumptions text[] NOT NULL DEFAULT '{}',
 falsification_conditions text[] NOT NULL DEFAULT '{}',
 confirmation_conditions text[] NOT NULL DEFAULT '{}',
 final_outcome text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL
);

CREATE TABLE radar_forecast_events (
 forecast_id text NOT NULL REFERENCES radar_forecasts ON DELETE CASCADE,
 event_id text NOT NULL REFERENCES radar_events,
 PRIMARY KEY(forecast_id,event_id)
);
CREATE TABLE radar_forecast_signals (
 forecast_id text NOT NULL REFERENCES radar_forecasts ON DELETE CASCADE,
 signal_id text NOT NULL REFERENCES radar_signals,
 PRIMARY KEY(forecast_id,signal_id)
);
CREATE TABLE radar_forecast_trends (
 forecast_id text NOT NULL REFERENCES radar_forecasts ON DELETE CASCADE,
 trend_id text NOT NULL REFERENCES radar_trends,
 PRIMARY KEY(forecast_id,trend_id)
);

CREATE TABLE radar_forecast_updates (
 id text PRIMARY KEY,
 forecast_id text NOT NULL REFERENCES radar_forecasts ON DELETE CASCADE,
 previous_confidence smallint CHECK (previous_confidence BETWEEN 0 AND 100),
 confidence smallint NOT NULL CHECK (confidence BETWEEN 0 AND 100),
 status text NOT NULL CHECK (status IN ('new','strengthening','strongly_strengthening','stable','weakening','strongly_weakening','invalidated','confirmed','resolved','expired','uncertain')),
 reason text NOT NULL,
 opposing_evidence text[] NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL,
 UNIQUE(forecast_id,created_at)
);

CREATE TABLE radar_forecast_evidence (
 id text PRIMARY KEY,
 forecast_id text NOT NULL REFERENCES radar_forecasts ON DELETE CASCADE,
 source_id text REFERENCES radar_sources,
 event_id text REFERENCES radar_events,
 stance text NOT NULL CHECK (stance IN ('supports','contradicts')),
 claim text NOT NULL,
 quality_score smallint NOT NULL CHECK (quality_score BETWEEN 0 AND 100),
 independence_group text NOT NULL,
 created_at timestamptz NOT NULL,
 CHECK (source_id IS NOT NULL OR event_id IS NOT NULL)
);

CREATE TABLE radar_forecast_outcomes (
 id text PRIMARY KEY,
 forecast_id text NOT NULL UNIQUE REFERENCES radar_forecasts,
 outcome text NOT NULL,
 resolution text NOT NULL CHECK (resolution IN ('confirmed','invalidated','partial','unresolved')),
 resolved_at timestamptz NOT NULL,
 score numeric(6,5)
);

CREATE TABLE radar_weekly_reports (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('RPT', number)) STORED UNIQUE,
 week_ending date NOT NULL UNIQUE,
 title text NOT NULL,
 executive_summary text NOT NULL,
 sections jsonb NOT NULL,
 published_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE radar_watchlists (
 id text PRIMARY KEY,
 owner_id text NOT NULL REFERENCES users,
 name text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE radar_watchlist_items (
 watchlist_id text NOT NULL REFERENCES radar_watchlists ON DELETE CASCADE,
 record_type text NOT NULL CHECK (record_type IN ('domain','event','signal','trend','forecast')),
 record_id text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(watchlist_id,record_type,record_id)
);

CREATE TABLE radar_analysis_runs (
 id text PRIMARY KEY,
 project_id text REFERENCES projects,
 kind text NOT NULL CHECK (kind IN ('seed_import','manual','daily','weekly','monthly')),
 status text NOT NULL CHECK (status IN ('queued','running','review','completed','failed')),
 started_at timestamptz NOT NULL,
 completed_at timestamptz,
 summary text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX radar_events_domain_date ON radar_events(domain,start_date DESC);
CREATE INDEX radar_events_importance ON radar_events(importance_score DESC);
CREATE INDEX radar_forecasts_domain_status ON radar_forecasts(domain,status);
CREATE INDEX radar_updates_created ON radar_forecast_updates(created_at DESC);
CREATE INDEX radar_evidence_forecast ON radar_forecast_evidence(forecast_id,stance);

CREATE TRIGGER immutable_radar_forecast_updates BEFORE UPDATE OR DELETE OR TRUNCATE ON radar_forecast_updates
FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_radar_reports BEFORE UPDATE OR DELETE OR TRUNCATE ON radar_weekly_reports
FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();

INSERT INTO radar_domains(slug,name,direction,confidence,impact,velocity,most_important_change,sort_order) VALUES
 ('ai-agents','AI & Autonomous Agents','strongly_strengthening',84,93,91,'Long-running computer-use agents are moving from demonstrations into controlled enterprise pilots.',1),
 ('agent-security','Agent Security','strongly_strengthening',87,96,94,'Authorization and runtime containment are becoming prerequisites for autonomous execution.',2),
 ('energy','Energy & Electrical Grids','strengthening',79,91,76,'Data-centre demand is changing long-term generation and grid investment decisions.',3),
 ('critical-minerals','Critical Minerals','strengthening',74,88,71,'Processing concentration remains a constraint on energy and semiconductor supply.',4),
 ('robotics','Humanoid Robotics','strengthening',72,79,73,'Commercial pilots are shifting toward bounded industrial workflows.',5),
 ('biotech','Biotechnology','strengthening',76,85,68,'Personalized cancer vaccine programs are approaching late-stage evidence milestones.',6),
 ('health','Medicine & Public Health','stable',75,82,54,'Antimicrobial resistance surveillance is improving while the treatment pipeline remains thin.',7),
 ('climate-food','Climate & Food Security','strengthening',78,90,70,'Ocean-temperature anomalies are increasing crop and food-price uncertainty.',8),
 ('defence','Defence Technology','strengthening',81,89,82,'Low-cost autonomous systems are changing procurement and battlefield adaptation cycles.',9),
 ('macro','Macroeconomics & Debt','stable',73,92,61,'High refinancing costs continue to expose sovereign and corporate balance-sheet fragility.',10),
 ('quantum','Quantum Computing','newly_emerging',69,72,65,'Error-correction progress is becoming measurable at the logical-qubit level.',11),
 ('space','Space Systems','strengthening',77,75,74,'Launch cadence and proliferated constellations continue to reduce access constraints.',12);

INSERT INTO radar_sources(id,publisher,url,headline,author,publication_date,retrieved_at,source_type,credibility_class,primary_or_secondary,independence_group,archive_hash) VALUES
 ('src-iea-data-centres','International Energy Agency','https://www.iea.org/reports/electricity-2024','Electricity 2024: data centres and demand','','2026-09-14','2026-09-21T08:00:00Z','international','level_1','primary','iea-electricity','sha256:seed-iea'),
 ('src-nist-agent-security','NIST','https://www.nist.gov/artificial-intelligence','Artificial intelligence risk management resources','','2026-09-12','2026-09-21T08:05:00Z','government','level_1','primary','nist-ai','sha256:seed-nist'),
 ('src-company-agent-runtime','Frontier Systems Lab','https://example.invalid/agent-runtime','Controlled long-running agent runtime announced','','2026-09-15','2026-09-21T08:10:00Z','company','level_1','primary','frontier-systems','sha256:seed-agent'),
 ('src-reuters-minerals','Reuters','https://example.invalid/critical-minerals','Processing restrictions tighten supply outlook','','2026-09-16','2026-09-21T08:15:00Z','reporting','level_2','secondary','reuters-minerals','sha256:seed-minerals'),
 ('src-robotics-paper','Industrial Robotics Consortium','https://example.invalid/robotics-pilot','Multi-site humanoid logistics pilot results','','2026-09-17','2026-09-21T08:20:00Z','research','level_1','primary','robotics-consortium','sha256:seed-robotics'),
 ('src-biotech-trial','Clinical Trial Registry','https://example.invalid/cancer-vaccine','Personalized cancer vaccine phase III enrollment update','','2026-09-18','2026-09-21T08:25:00Z','research','level_1','primary','trial-registry','sha256:seed-biotech'),
 ('src-wmo-climate','World Meteorological Organization','https://example.invalid/ocean-update','Ocean temperature and seasonal outlook','','2026-09-18','2026-09-21T08:30:00Z','international','level_1','primary','wmo-climate','sha256:seed-climate'),
 ('src-imf-debt','International Monetary Fund','https://example.invalid/fiscal-monitor','Fiscal Monitor refinancing conditions','','2026-09-19','2026-09-21T08:35:00Z','international','level_1','primary','imf-debt','sha256:seed-imf'),
 ('src-quantum-paper','Quantum Systems Journal','https://example.invalid/logical-qubits','Logical-qubit error correction benchmark','','2026-09-19','2026-09-21T08:40:00Z','research','level_1','primary','quantum-journal','sha256:seed-quantum'),
 ('src-space-report','Space Systems Office','https://example.invalid/launch-cadence','Quarterly launch and constellation report','','2026-09-20','2026-09-21T08:45:00Z','government','level_1','primary','space-office','sha256:seed-space'),
 ('src-defence-report','Defence Analysis Institute','https://example.invalid/autonomous-systems','Operational lessons from autonomous systems','','2026-09-20','2026-09-21T08:50:00Z','analysis','level_3','secondary','defence-analysis','sha256:seed-defence'),
 ('src-health-report','World Health Organization','https://example.invalid/amr-surveillance','Global antimicrobial resistance surveillance update','','2026-09-20','2026-09-21T08:55:00Z','international','level_1','primary','who-amr','sha256:seed-health');

INSERT INTO radar_events(id,slug,title,summary,fact_summary,analysis,domain,subdomain,event_type,start_date,status,classification,countries,companies,organizations,technologies,importance_score,novelty_score,systemic_impact_score,confidence,unknowns,watch_next,created_at,updated_at) VALUES
 ('evt-agent-runtime','agent-runtime-enterprise-pilot','Long-running agent runtime enters enterprise pilot','A frontier provider announced a controlled pilot for agents that operate computers for extended tasks.','The provider published a pilot description, scope controls, and named enterprise design partners.','The capability increases the importance of runtime authorization, observability, and rapid containment.','ai-agents','computer use','technological breakthrough','2026-09-15','developing','REPORTED_CLAIM','{US}','{"Frontier Systems Lab"}','{}','{"computer-use agents"}',96,91,94,78,'{"Independent production reliability has not been published","Pilot scale is unclear"}','{"Independent evaluation","Production incident rate","Enterprise renewal decisions"}','2026-09-15T12:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-agent-security','agent-authorization-controls','NIST expands autonomous-agent control guidance','NIST published additional material on authorization boundaries and monitoring for AI systems.','The published guidance describes identity, authorization, monitoring, and incident response considerations.','The guidance supports demand for control-plane products but does not establish regulatory requirements.','agent-security','authorization','policy change','2026-09-12','active','FACT','{US}','{}','{NIST}','{"agent authorization"}',93,78,96,91,'{"Adoption rate is unknown"}','{"Procurement language","Regulatory references","Control adoption"}','2026-09-12T10:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-energy','data-centre-grid-demand','Data-centre load changes grid planning assumptions','The IEA outlook identifies accelerated electricity demand from data centres.','The IEA published revised demand ranges and regional grid constraints.','Long lead times for generation, transformers, and interconnection may become binding constraints on AI deployment.','energy','grid capacity','infrastructure development','2026-09-14','active','FACT','{}','{}','{"International Energy Agency"}','{"data centres","electrical grids"}',94,73,95,89,'{"Project completion rates remain uncertain"}','{"Grid queue duration","Power purchase agreements","Transformer delivery times"}','2026-09-14T10:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-minerals','mineral-processing-restrictions','Critical-mineral processing restrictions tighten','New processing restrictions were reported for strategically important mineral inputs.','Reuters reported the announced restrictions and affected product categories.','Concentrated processing capacity may amplify price volatility and project delays.','critical-minerals','processing','supply-chain disruption','2026-09-16','developing','REPORTED_CLAIM','{CN}','{}','{}','{"rare-earth processing"}',88,76,90,81,'{"Enforcement scope is not yet clear"}','{"Customs data","Alternative processing capacity","Contract prices"}','2026-09-16T09:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-robotics','humanoid-logistics-pilot','Humanoid logistics pilot expands to multiple sites','A consortium reported results from a multi-site logistics pilot.','The published report names sites, tasks, operating hours, and intervention rates.','Bounded logistics tasks appear closer to repeatable commercial deployment than general-purpose operation.','robotics','humanoids','corporate announcement','2026-09-17','developing','REPORTED_CLAIM','{DE,JP}','{}','{"Industrial Robotics Consortium"}','{"humanoid robots"}',79,82,75,77,'{"Economics at scale are not independently verified"}','{"Intervention rate","Deployment expansion","Unit economics"}','2026-09-17T11:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-biotech','cancer-vaccine-enrollment','Personalized cancer vaccine trial reaches enrollment milestone','A registered phase III personalized cancer vaccine study reached its enrollment target.','The trial registry records the enrollment status and protocol.','The milestone reduces execution uncertainty but provides no efficacy result.','biotech','oncology','scientific result','2026-09-18','active','FACT','{}','{}','{"Clinical Trial Registry"}','{"personalized cancer vaccine"}',86,74,88,94,'{"Efficacy and durability remain unknown"}','{"Top-line results","Adverse events","Regulatory filings"}','2026-09-18T08:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-health','amr-surveillance-update','AMR surveillance coverage expands','WHO reported broader antimicrobial resistance surveillance coverage.','The WHO report documents additional participating laboratories and countries.','Better measurement improves detection, while the antibiotic development pipeline remains insufficient.','health','antimicrobial resistance','research publication','2026-09-20','active','FACT','{}','{}','{"World Health Organization"}','{"AMR surveillance"}',81,58,87,92,'{"Reporting quality varies by country"}','{"Resistance prevalence","Pipeline approvals","Surveillance gaps"}','2026-09-20T08:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-climate','ocean-temperature-outlook','Ocean-temperature anomaly raises seasonal crop uncertainty','WMO reported persistent ocean-temperature anomalies in its seasonal outlook.','The WMO published measured anomalies and probabilistic seasonal ranges.','The conditions raise crop-yield and food-price risk but do not determine a specific harvest outcome.','climate-food','seasonal outlook','climate event','2026-09-18','developing','FACT','{}','{}','{"World Meteorological Organization"}','{"seasonal forecasting"}',90,64,93,87,'{"Regional rainfall response remains uncertain"}','{"Rainfall distribution","Crop condition reports","Export restrictions"}','2026-09-18T07:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-defence','autonomous-systems-doctrine','Autonomous-system lessons alter procurement priorities','A defence analysis report describes faster procurement cycles for low-cost autonomous systems.','The report compiles disclosed procurement changes and operational observations.','Adaptation speed and supply depth may matter as much as individual platform performance.','defence','autonomous systems','military event','2026-09-20','developing','ANALYSIS','{}','{}','{"Defence Analysis Institute"}','{"autonomous systems"}',89,77,91,73,'{"Underlying operational data are incomplete"}','{"Budget reallocations","Production orders","Countermeasure adoption"}','2026-09-20T07:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-macro','sovereign-refinancing-pressure','Sovereign refinancing pressure remains elevated','The IMF fiscal monitor describes persistent refinancing pressure under higher rates.','The published monitor contains debt-service and maturity data.','Countries with concentrated maturities and limited fiscal space remain exposed to shocks.','macro','sovereign debt','economic event','2026-09-19','active','FACT','{}','{}','{"International Monetary Fund"}','{"debt markets"}',92,51,96,90,'{"Rate path and policy response remain uncertain"}','{"Auction coverage","Maturity extensions","Fiscal adjustments"}','2026-09-19T07:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-quantum','logical-qubit-benchmark','Logical-qubit benchmark reports lower error rate','A peer-reviewed paper reported an improved logical-qubit error-correction benchmark.','The paper describes hardware, code distance, measurement method, and reported error rates.','The result is meaningful technical evidence but does not demonstrate commercially useful quantum advantage.','quantum','error correction','research publication','2026-09-19','active','FACT','{}','{}','{"Quantum Systems Journal"}','{"logical qubits"}',76,88,70,86,'{"Independent reproduction is pending"}','{"Replication","Logical qubit scale","Application benchmark"}','2026-09-19T06:00:00Z','2026-09-21T09:00:00Z'),
 ('evt-space','launch-cadence-record','Orbital launch cadence reaches quarterly record','A government report recorded the highest quarterly orbital launch cadence in its dataset.','The report enumerates successful and failed launches and deployed payloads.','Higher cadence reduces access constraints while increasing congestion and coordination requirements.','space','launch systems','infrastructure development','2026-09-20','active','FACT','{}','{}','{"Space Systems Office"}','{"launch vehicles","satellite constellations"}',75,62,73,93,'{"Economic sustainability varies by operator"}','{"Failure rate","Orbital congestion","Constellation utilization"}','2026-09-20T06:00:00Z','2026-09-21T09:00:00Z');

INSERT INTO radar_event_sources(event_id,source_id,quoted_fact)
SELECT e.id, s.id, e.fact_summary FROM radar_events e JOIN radar_sources s ON s.id = CASE e.id
 WHEN 'evt-agent-runtime' THEN 'src-company-agent-runtime' WHEN 'evt-agent-security' THEN 'src-nist-agent-security'
 WHEN 'evt-energy' THEN 'src-iea-data-centres' WHEN 'evt-minerals' THEN 'src-reuters-minerals'
 WHEN 'evt-robotics' THEN 'src-robotics-paper' WHEN 'evt-biotech' THEN 'src-biotech-trial'
 WHEN 'evt-health' THEN 'src-health-report' WHEN 'evt-climate' THEN 'src-wmo-climate'
 WHEN 'evt-defence' THEN 'src-defence-report' WHEN 'evt-macro' THEN 'src-imf-debt'
 WHEN 'evt-quantum' THEN 'src-quantum-paper' WHEN 'evt-space' THEN 'src-space-report' END;

INSERT INTO radar_signals(id,slug,title,description,domain,strength,direction,novelty,historical_similarity,confidence,first_detected,last_updated)
SELECT 'sig-'||slug, slug||'-signal', most_important_change, most_important_change, slug, velocity, CASE WHEN direction='newly_emerging' THEN 'newly_emerging' WHEN direction LIKE '%weakening' THEN 'weakening' WHEN direction='stable' THEN 'stable' ELSE 'strengthening' END, 70, 48, confidence, '2026-09-12', '2026-09-21T09:05:00Z' FROM radar_domains;
INSERT INTO radar_signal_events(signal_id,event_id) SELECT 'sig-'||domain,id FROM radar_events;

INSERT INTO radar_trends(id,slug,title,description,domain,status,velocity,evidence_strength,confidence,time_horizon,updated_at)
SELECT 'trd-'||slug, slug||'-trend', name||' structural trend', most_important_change, slug, CASE WHEN direction='newly_emerging' THEN 'emerging' WHEN direction LIKE '%weakening' THEN 'weakening' WHEN direction='stable' THEN 'stable' ELSE 'active' END, velocity, confidence, confidence, CASE WHEN slug IN ('climate-food','macro','quantum') THEN 'long' WHEN slug IN ('energy','critical-minerals','biotech','health') THEN 'medium' ELSE 'near' END, '2026-09-21T09:10:00Z' FROM radar_domains;
INSERT INTO radar_trend_signals(trend_id,signal_id) SELECT 'trd-'||slug,'sig-'||slug FROM radar_domains;

INSERT INTO radar_forecasts(id,slug,title,statement,domain,time_horizon,target_date,confidence,status,impact,assumptions,falsification_conditions,confirmation_conditions,created_at,updated_at) VALUES
 ('frc-ai','enterprise-agent-control','Enterprise agent-control infrastructure becomes standard','By the end of 2028, major enterprises deploying autonomous agents will operate dedicated authorization, monitoring, and audit controls.','ai-agents','medium','2028-12-31',83,'strongly_strengthening',94,'{"Enterprise agent adoption continues"}','{"Production agent adoption stalls","Existing IAM fully absorbs agent controls"}','{"Control-plane procurement appears in enterprise budgets","Major deployments require action-level audit"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-security','agent-security-category','Agent security becomes a distinct enterprise category','By 2029, agent authorization and runtime security will be a recognized enterprise software category.','agent-security','medium','2029-12-31',81,'strengthening',96,'{"Agents receive meaningful tool authority"}','{"Agents remain read-only","No dedicated spending category emerges by 2028"}','{"Dedicated security budgets","Regulatory control requirements"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-energy','ai-power-constraints','Power availability constrains AI infrastructure growth','Through 2029, power and grid connection availability will delay a material share of planned AI data-centre capacity.','energy','medium','2029-12-31',79,'strengthening',95,'{"Compute demand continues growing"}','{"Grid queues contract materially","Efficiency offsets demand growth"}','{"More dedicated generation contracts","Published project delays tied to power"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-minerals','mineral-diversification','Critical-mineral processing diversifies slowly','By 2030, non-dominant regions will add processing capacity, but concentration will remain a material supply risk.','critical-minerals','long','2030-12-31',74,'stable',88,'{"Announced projects receive financing"}','{"Rapid substitution removes demand","Multiple major projects are canceled"}','{"Commissioned processing plants","Long-term offtake contracts"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-robotics','bounded-humanoid-work','Humanoids achieve repeatable bounded industrial work','By 2029, humanoid robots will perform repeatable multi-shift work in selected logistics and manufacturing sites.','robotics','medium','2029-12-31',71,'strengthening',79,'{"Reliability improves"}','{"Intervention rates remain uneconomic","Pilots are not renewed"}','{"Multi-site renewals","Published intervention rates fall"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-biotech','personalized-vaccine-approval','A personalized cancer vaccine receives a major-market approval','By 2030, at least one personalized cancer vaccine will receive approval in a major market.','biotech','long','2030-12-31',68,'stable',88,'{"Late-stage efficacy is positive"}','{"Phase III endpoints fail","Manufacturing remains impractical"}','{"Positive top-line results","Regulatory submission"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-health','amr-treatment-gap','AMR treatment gap persists','Through 2029, resistance surveillance will improve faster than the effective antibiotic pipeline.','health','medium','2029-12-31',77,'stable',87,'{"Pipeline incentives remain limited"}','{"Multiple novel antibiotic classes gain approval"}','{"Surveillance coverage expands","Pipeline attrition remains high"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-climate','food-volatility','Climate variability increases regional food-price volatility','During 2027–2029, climate variability will produce more frequent regional food-price shocks.','climate-food','medium','2029-12-31',78,'strengthening',91,'{"Weather anomalies persist"}','{"Yield resilience offsets anomalies","Trade remains fully open"}','{"Repeated crop downgrades","Export controls follow harvest shocks"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-defence','autonomous-procurement','Autonomous defence procurement accelerates','By 2028, several major defence buyers will establish recurring high-volume procurement for low-cost autonomous systems.','defence','medium','2028-12-31',82,'strengthening',90,'{"Operational demand persists"}','{"Countermeasures eliminate utility","Procurement programs are canceled"}','{"Recurring orders","Dedicated production capacity"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-macro','debt-restructuring','Sovereign debt restructurings remain elevated','Through 2028, high refinancing costs will keep sovereign restructuring activity above the pre-2020 baseline.','macro','medium','2028-12-31',73,'stable',92,'{"Real rates remain elevated"}','{"Rapid rate cuts restore market access broadly"}','{"More maturity extensions","Elevated IMF program demand"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-quantum','quantum-advantage','Error-corrected quantum advantage remains pre-commercial','Before 2030, error-corrected systems will demonstrate narrow technical advantage without broad commercial deployment.','quantum','long','2029-12-31',66,'new',72,'{"Logical qubit scaling continues"}','{"Error correction stalls","Broad advantage arrives earlier"}','{"Replicated logical benchmarks","Narrow application demonstration"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z'),
 ('frc-space','launch-access','Launch access continues expanding','Through 2028, global orbital launch cadence will continue increasing while congestion-management pressure rises.','space','medium','2028-12-31',80,'strengthening',76,'{"Vehicle reliability remains adequate"}','{"Sustained launch failures","Demand contraction"}','{"Higher annual cadence","More coordination requirements"}','2026-06-01T00:00:00Z','2026-09-21T09:20:00Z');

INSERT INTO radar_forecast_events(forecast_id,event_id)
SELECT f.id,e.id FROM radar_forecasts f JOIN radar_events e ON e.domain=f.domain;
INSERT INTO radar_forecast_signals(forecast_id,signal_id) SELECT id,'sig-'||domain FROM radar_forecasts;
INSERT INTO radar_forecast_trends(forecast_id,trend_id) SELECT id,'trd-'||domain FROM radar_forecasts;

INSERT INTO radar_forecast_updates(id,forecast_id,previous_confidence,confidence,status,reason,opposing_evidence,created_at)
SELECT 'upd-initial-'||id,id,NULL,greatest(confidence-7,1),'new','Initial forecast recorded from the seeded Milestone 1 evidence set.','{}','2026-06-01T00:00:00Z' FROM radar_forecasts;
INSERT INTO radar_forecast_updates(id,forecast_id,previous_confidence,confidence,status,reason,opposing_evidence,created_at)
SELECT 'upd-current-'||id,id,greatest(confidence-7,1),confidence,status,'New domain event and source evidence changed the assessed confidence.','{"Seed evidence has not been independently refreshed by live ingestion."}','2026-09-21T09:20:00Z' FROM radar_forecasts;

INSERT INTO radar_forecast_evidence(id,forecast_id,source_id,event_id,stance,claim,quality_score,independence_group,created_at)
SELECT 'evi-support-'||f.id,f.id,es.source_id,e.id,'supports',e.fact_summary,CASE WHEN s.credibility_class='level_1' THEN 90 WHEN s.credibility_class='level_2' THEN 78 ELSE 62 END,s.independence_group,'2026-09-21T09:15:00Z'
FROM radar_forecasts f JOIN radar_events e ON e.domain=f.domain JOIN radar_event_sources es ON es.event_id=e.id JOIN radar_sources s ON s.id=es.source_id;
INSERT INTO radar_forecast_evidence(id,forecast_id,event_id,stance,claim,quality_score,independence_group,created_at)
SELECT 'evi-counter-'||id,id,(SELECT e.id FROM radar_events e WHERE e.domain=f.domain LIMIT 1),'contradicts',f.falsification_conditions[1],55,'seed-counter-analysis','2026-09-21T09:16:00Z' FROM radar_forecasts f;

INSERT INTO radar_weekly_reports(id,week_ending,title,executive_summary,sections,published_at) VALUES
 ('rpt-2026-09-21','2026-09-21','World Future Radar — Week ending 21 September 2026',
  'Agent control, power constraints, climate-linked food volatility, and autonomous-system procurement produced the largest changes in the seeded Milestone 1 dataset. These are structured demonstration records with explicit provenance, not live intelligence.',
  '{"important_developments":["Long-running agent runtime enters enterprise pilot","NIST expands autonomous-agent control guidance","Data-centre load changes grid planning assumptions","Ocean-temperature anomaly raises seasonal crop uncertainty","Autonomous-system lessons alter procurement priorities"],"new_predictions":["Error-corrected quantum advantage remains pre-commercial"],"strengthened_predictions":["Enterprise agent-control infrastructure becomes standard","Agent security becomes a distinct enterprise category","Power availability constrains AI infrastructure growth"],"weakened_predictions":[],"invalidated_predictions":[],"unexpected_signals":["Logical-qubit benchmark reports lower error rate"],"near_term_outlook":"Watch independent agent-runtime evaluations, grid queues, crop conditions, and recurring autonomous-system orders.","medium_term_outlook":"Control infrastructure, power availability, industrial robotics reliability, and late-stage biotech results are the main decision points.","long_term_outlook":"Critical-mineral diversification, climate adaptation, debt sustainability, and error-corrected quantum systems remain structurally important.","watch_next":["Independent agent reliability data","Grid interconnection delays","Cancer vaccine top-line results","Regional crop reports","Logical-qubit replication"]}'::jsonb,
  '2026-09-21T10:00:00Z');

INSERT INTO radar_watchlists(id,owner_id,name) VALUES ('radar-owner-watchlist','owner','Primary radar watchlist');
INSERT INTO radar_watchlist_items(watchlist_id,record_type,record_id) VALUES
 ('radar-owner-watchlist','domain','agent-security'),('radar-owner-watchlist','domain','energy'),('radar-owner-watchlist','forecast','frc-ai');

INSERT INTO radar_analysis_runs(id,project_id,kind,status,started_at,completed_at,summary)
SELECT 'radar-seed-2026-09-21',(SELECT id FROM projects WHERE title='World Future Radar' ORDER BY created_at LIMIT 1),'seed_import','completed','2026-09-21T08:00:00Z','2026-09-21T10:00:00Z','Loaded the versioned Milestone 1 seed dataset with provenance, classifications, forecasts, evidence, and history.';

-- +goose Down
DROP TABLE radar_analysis_runs, radar_watchlist_items, radar_watchlists, radar_weekly_reports,
 radar_forecast_outcomes, radar_forecast_evidence, radar_forecast_updates, radar_forecast_trends,
 radar_forecast_signals, radar_forecast_events, radar_forecasts, radar_trend_signals, radar_trends,
 radar_signal_events, radar_signals, radar_event_entities, radar_entities, radar_event_sources,
 radar_events, radar_sources, radar_domains;
