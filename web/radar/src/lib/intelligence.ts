import type { RadarEventSummary } from "@radar/types/radar";

export type ConsequenceCertainty = "observed" | "reported" | "analysis" | "likely" | "forecast" | "speculative";

export interface ConsequenceNode {
  label: string;
  certainty: ConsequenceCertainty;
}

export interface ConsequenceStory {
  outcome: string;
  mechanism: string;
  who: string;
  horizon: string;
  nodes: ConsequenceNode[];
}

type DomainStory = Omit<ConsequenceStory, "nodes"> & { effects: [string, string] };

const stories: Record<string, DomainStory> = {
  "ai-agents": {
    outcome: "Operational AI requires a new control layer",
    mechanism: "Long-running software can exercise more authority over tools and workflows.",
    who: "Enterprise security, software teams, and regulated operators",
    horizon: "1–3 years",
    effects: ["Software receives broader operational authority", "Authorization and containment become enterprise requirements"],
  },
  "agent-security": {
    outcome: "Agent security becomes a distinct enterprise category",
    mechanism: "Formal guidance turns runtime identity and action controls into procurement requirements.",
    who: "Security leaders, platform teams, and software vendors",
    horizon: "1–3 years",
    effects: ["Agent controls enter security architecture", "Dedicated control-plane procurement grows"],
  },
  energy: {
    outcome: "Electricity availability constrains AI expansion",
    mechanism: "Data-centre load grows faster than some grids can add generation and connections.",
    who: "Cloud operators, utilities, industrial users, and energy consumers",
    horizon: "1–5 years",
    effects: ["Grid queues and equipment lead times lengthen", "Generation, storage, and transmission investment rises"],
  },
  "climate-food": {
    outcome: "Climate variability increases food-price volatility",
    mechanism: "Ocean anomalies alter regional rainfall and crop conditions.",
    who: "Farmers, food importers, consumers, and monetary authorities",
    horizon: "0–3 years",
    effects: ["Regional crop uncertainty increases", "Yield shocks may transmit into food prices and inflation"],
  },
  "critical-minerals": {
    outcome: "Supply concentration drives diversification policy",
    mechanism: "Restrictions at concentrated processing stages propagate through dependent supply chains.",
    who: "Manufacturers, energy developers, and industrial-policy agencies",
    horizon: "1–5 years",
    effects: ["Input prices and delivery risk increase", "Alternative refining and stockpiling receive investment"],
  },
  robotics: {
    outcome: "Bounded industrial robotics scales before general-purpose use",
    mechanism: "Repeatable tasks make reliability and economics easier to validate.",
    who: "Logistics operators, manufacturers, and industrial workers",
    horizon: "1–3 years",
    effects: ["Multi-site pilots test repeatability", "Commercial adoption concentrates in bounded workflows"],
  },
  biotech: {
    outcome: "Personalized vaccines approach a decisive evidence point",
    mechanism: "Enrollment completion reduces execution uncertainty but leaves efficacy unresolved.",
    who: "Patients, oncology teams, manufacturers, and regulators",
    horizon: "1–4 years",
    effects: ["Late-stage evidence becomes available", "Positive results could accelerate regulatory review"],
  },
  health: {
    outcome: "Resistance visibility improves faster than treatment capacity",
    mechanism: "Wider surveillance detects more resistance while the drug pipeline remains limited.",
    who: "Health systems, patients, laboratories, and public-health agencies",
    horizon: "0–3 years",
    effects: ["Detection and comparison improve", "Treatment gaps become clearer and more urgent"],
  },
  defence: {
    outcome: "Defence procurement shifts toward faster, repeated buying",
    mechanism: "Low-cost autonomous systems reward adaptation speed and production depth.",
    who: "Defence buyers, manufacturers, operators, and regulators",
    horizon: "0–3 years",
    effects: ["Procurement cycles shorten", "Recurring orders and countermeasure investment increase"],
  },
  macro: {
    outcome: "Refinancing pressure keeps debt stress elevated",
    mechanism: "Higher borrowing costs meet concentrated maturities and limited fiscal space.",
    who: "Governments, creditors, taxpayers, and exposed companies",
    horizon: "0–3 years",
    effects: ["Debt service consumes more fiscal capacity", "Restructuring and policy pressure remain elevated"],
  },
  quantum: {
    outcome: "Error correction advances before broad commercial utility",
    mechanism: "Lower logical error rates improve technical feasibility without proving useful advantage.",
    who: "Research labs, hardware companies, investors, and specialist users",
    horizon: "3–10 years",
    effects: ["Logical-qubit scaling becomes more credible", "Narrow advantage may precede commercial deployment"],
  },
  space: {
    outcome: "Cheaper access increases both capacity and congestion",
    mechanism: "Higher launch cadence expands deployment while adding coordination demands.",
    who: "Satellite operators, regulators, launch providers, and space users",
    horizon: "0–3 years",
    effects: ["More constellations can be deployed", "Congestion management becomes more important"],
  },
};

const fallback: DomainStory = {
  outcome: "The development could alter its wider system",
  mechanism: "The observed event changes incentives, constraints, or available capabilities.",
  who: "Organizations and people exposed to this domain",
  horizon: "Uncertain",
  effects: ["Immediate operating conditions change", "A broader second-order response may follow"],
};

export function consequenceStory(event: RadarEventSummary): ConsequenceStory {
  const story = stories[event.domain] ?? fallback;
  return {
    ...story,
    nodes: [
      { label: event.title, certainty: event.classification === "FACT" ? "observed" : event.classification === "REPORTED_CLAIM" ? "reported" : event.classification === "FORECAST" ? "forecast" : event.classification === "UNCERTAIN" ? "speculative" : "analysis" },
      { label: story.effects[0], certainty: "analysis" },
      { label: story.effects[1], certainty: "likely" },
      { label: event.forecast?.title ?? story.outcome, certainty: event.forecast ? "forecast" : "speculative" },
    ],
  };
}

export function importanceCategory(score: number): "CRITICAL" | "VERY HIGH" | "HIGH" | "MODERATE" | "LOW" {
  if (score >= 95) return "CRITICAL";
  if (score >= 85) return "VERY HIGH";
  if (score >= 70) return "HIGH";
  if (score >= 50) return "MODERATE";
  return "LOW";
}

export function evidenceStrength(event: RadarEventSummary): "HIGH" | "MODERATE" | "LOW" {
  if (event.confidence >= 85 && event.source_count > 0) return "HIGH";
  if (event.confidence >= 65) return "MODERATE";
  return "LOW";
}

export function horizonLabel(value: "near" | "medium" | "long" | undefined): string {
  if (value === "near") return "0–6 months";
  if (value === "long") return "3–10 years";
  return "1–3 years";
}
