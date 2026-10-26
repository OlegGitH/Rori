"use client";
import { useRadarData } from "@radar/features/radar/use-radar-data";
export function useScience<T>(path: string) {
  const { data, error, loading } = useRadarData<T>(path);
  return { data, error: error || null, loading };
}
