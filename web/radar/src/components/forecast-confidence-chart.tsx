"use client";

import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

const tooltip = { borderRadius: 8, border: "1px solid #ddd5c9", background: "#fcfaf5", color: "#2a2824", fontSize: 11, boxShadow: "0 8px 24px rgba(78,61,42,.10)" };

export function ForecastConfidenceChart({ data }: { data: Array<{ date: string; confidence: number }> }) {
  return <ResponsiveContainer width="100%" height={240}><LineChart data={data} margin={{ left: -15, right: 15, top: 8 }}><CartesianGrid stroke="#ddd5c9" vertical={false} /><XAxis dataKey="date" tick={{ fontSize: 10, fill: "#6f6961" }} axisLine={false} tickLine={false} /><YAxis domain={[0, 100]} tick={{ fontSize: 10, fill: "#6f6961" }} axisLine={false} tickLine={false} unit="%" /><Tooltip contentStyle={tooltip} formatter={(value) => [`${value}%`, "Editorial confidence (uncalibrated)"]} /><Line type="monotone" dataKey="confidence" stroke="#74848c" strokeWidth={2.5} dot={{ fill: "#fcfaf5", stroke: "#74848c", strokeWidth: 2, r: 4 }} /></LineChart></ResponsiveContainer>;
}
