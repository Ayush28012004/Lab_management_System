import dynamic from "next/dynamic";

// The dashboard seeds its PC list with randomized mock data, so it's
// rendered client-only to avoid a server/client markup mismatch.
const Dashboard = dynamic(() => import("@/components/Dashboard"), {
  ssr: false,
});

export default function Home() {
  return <Dashboard />;
}
