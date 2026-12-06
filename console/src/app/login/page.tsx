import { LoginForm } from "@/features/operations/login-form";

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ expired?: string }> }) {
  const { expired } = await searchParams;
  return (
    <main className="center">
      <LoginForm expired={expired === "1"} />
    </main>
  );
}
