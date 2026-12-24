import { useTheme, type Theme } from "./theme";

const choices: { value: Theme; label: string }[] = [
  { value: "auto", label: "Auto" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

// Chooses light or dark pages, or leaves it to the system.
export function ThemeSwitch() {
  const [theme, choose] = useTheme();
  return (
    <div className="theme" role="group" aria-label="Colours">
      {choices.map((choice) => (
        <button
          key={choice.value}
          type="button"
          aria-pressed={theme === choice.value}
          onClick={() => choose(choice.value)}
        >
          {choice.label}
        </button>
      ))}
    </div>
  );
}
