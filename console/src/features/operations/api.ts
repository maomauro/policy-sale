import { LoginResponse, SessionResponse } from "@/shared/contract";
import { callOrchestrator } from "@/shared/orchestrator";

export function login(username: string, password: string): Promise<LoginResponse> {
  return callOrchestrator("/auth/login", { method: "POST", body: { username, password }, schema: LoginResponse });
}

export function getSession(token: string): Promise<SessionResponse> {
  return callOrchestrator("/auth/session", { token, schema: SessionResponse });
}
