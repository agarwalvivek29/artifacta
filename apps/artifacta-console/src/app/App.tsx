import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { lazy, Suspense } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { ToastProvider } from "../components/Toast";
import { Dashboard } from "../features/dashboard/Dashboard";
import { Signin } from "../features/signin/Signin";
import { Viewer } from "../features/viewer/Viewer";
import { useMe } from "./session";

// Docs are their own chunk, so the dashboard and viewer don't carry them.
const Docs = lazy(() => import("../features/docs/Docs"));

const qc = new QueryClient({
  defaultOptions: { queries: { refetchOnWindowFocus: false } },
});

function Home() {
  const me = useMe();
  if (me.isPending) return null;
  if (!me.data) return <Signin />;
  return <Dashboard me={me.data} />;
}

export function App() {
  return (
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <BrowserRouter>
          <Routes>
            <Route path="/" element={<Home />} />
            {/* The viewer works signed out too: LINK artifacts admit anonymous
                viewers (ADR-0018); the API decides, the page just asks. */}
            <Route path="/a/:slug" element={<Viewer />} />
            {/* Docs are public: static content that already ships in /_static. */}
            <Route
              path="/docs"
              element={
                <Suspense fallback={null}>
                  <Docs />
                </Suspense>
              }
            />
            <Route
              path="/docs/:page"
              element={
                <Suspense fallback={null}>
                  <Docs />
                </Suspense>
              }
            />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </BrowserRouter>
      </ToastProvider>
    </QueryClientProvider>
  );
}
