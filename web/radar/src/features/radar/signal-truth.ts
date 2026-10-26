export function catalogNotice(dataset: string | null | undefined) {
  const seeded = dataset?.startsWith("seeded_") === true;
  return {
    title: seeded ? "Demonstration analytical catalog" : "Analytical catalog · origin not verified",
    detail: seeded
      ? "Seeded events, forecasts and scores demonstrate the analysis workflow. They are not current news or verified predictions."
      : "The catalog origin has not been confirmed for this response. Do not treat its assessments as verified current intelligence.",
  };
}

export function assessmentSummary(strengthened: number, weakened: number) {
  return `${strengthened} strengthened and ${weakened} weakened forecasts in the saved catalog. This comparison does not measure global stability or current world conditions.`;
}

export const analyticalLimits = "Confidence and impact are saved editorial assessments, not calibrated probabilities. Source counts do not establish independence or verification. Consequence chains are domain templates, not agent-generated findings.";
