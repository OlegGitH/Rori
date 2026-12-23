"use client";

import { createContext, useContext } from "react";
import type { AuthUser } from "@/lib/auth";

// Reuse the shell's verified identity; mobile does not maintain another session.
export const ConsoleIdentity = createContext<AuthUser | null>(null);
export const useConsoleIdentity = () => useContext(ConsoleIdentity);
