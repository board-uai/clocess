import { Navigate, createBrowserRouter } from "react-router-dom";
import App from "./App";
import { Account, Profile } from "./pages/Account";
import { Servers } from "./pages/Account/servers";
import { RequireAuth } from "@clocess/shared/auth";
import ErrorPage from "./pages/ErrorPage";

// the mock dashboard (pages/Account/Dashboard.tsx, dashboard/) stays on disk but is not
// routed until its mockup is approved; servers is the account home
export const router = createBrowserRouter([
  {
    path: "/",
    element: <App />,
    errorElement: <ErrorPage />,
    children: [
      { index: true, element: <Navigate to="/account" replace /> },
      {
        element: <RequireAuth loginUrl={import.meta.env.VITE_WEBSITE_URL} />,
        children: [
          {
            path: "account",
            element: <Account />,
            children: [
              { index: true, element: <Navigate to="servers" replace /> },
              { path: "servers", element: <Servers /> },
              { path: "profile", element: <Profile /> },
            ],
          },
        ],
      },
    ],
  },
]);
