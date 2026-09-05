import type { Config } from "tailwindcss";

const config: Config = {
  content: [
    "./app/**/*.{ts,tsx}",
    "./components/**/*.{ts,tsx}",
    "./lib/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        paper: "#EDF0F3",
        panel: "#FAFBFC",
        ink: "#16202E",
        "ink-soft": "#5A6B7D",
        "ink-faint": "#8B98A8",
        line: "#C7D1DB",
        "line-strong": "#9AA7B5",
        accent: "#0E7C7B",
        "accent-dark": "#0A5F5E",
        amber: "#B4790E",
        "amber-bg": "#FBF0DA",
        "amber-border": "#EFD6A3",
        green: "#2F8F5B",
        "green-bg": "#E4F2E9",
        "green-border": "#BCE0CB",
        red: "#B23A2E",
        "red-bg": "#F7E6E3",
        "red-border": "#E7C3BC",
        sidebar: "#16202E",
        "sidebar-line": "#2B3A4C",
        "sidebar-hover": "#1E2A3A",
        "sidebar-text": "#DCE3EA",
        "sidebar-text-dim": "#B7C2CE",
        "sidebar-text-faint": "#7A8899",
        "sidebar-id": "#7FA9A8",
      },
      fontFamily: {
        sans: ["'IBM Plex Sans'", "sans-serif"],
        mono: ["'IBM Plex Mono'", "monospace"],
      },
      backgroundImage: {
        grid: `linear-gradient(#C7D1DB 1px, transparent 1px), linear-gradient(90deg, #C7D1DB 1px, transparent 1px)`,
      },
      backgroundSize: {
        grid: "28px 28px",
      },
    },
  },
  plugins: [],
};

export default config;
