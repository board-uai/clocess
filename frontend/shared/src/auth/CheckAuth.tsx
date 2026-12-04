import { Outlet } from "react-router-dom";
import { signInUrl, useSession } from "./session";

/** a tab that was signed in lands on "you were signed out", a fresh one on sign in */
export function RequireAuth({ loginUrl }: { loginUrl: string }) {
  const { user, status } = useSession();

  if (status === "checking") {
    return null;
  }

  if (!user) {
    window.location.href = signInUrl(loginUrl);
    return null;
  }

  return <Outlet />;
}

export function RedirectIfAuthed({ appUrl }: { appUrl: string }) {
  const { user, status } = useSession();

  if (status === "checking") {
    return null;
  }

  if (user) {
    window.location.href = `${appUrl}/account`;
    return null;
  }

  return <Outlet />;
}
