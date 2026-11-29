import { ImagePicker } from "./picker";
import { LETTERINGS, useTheme, type Lettering } from "./ThemeProvider";

/** The Reading Room's choice of type, each option shown in its own letters. The Clean theme always uses system fonts. */
export function LetteringPicker() {
  const { lettering, setLettering } = useTheme();
  return (
    <ImagePicker label="Lettering" value={lettering} onValue={(v) => setLettering(v as Lettering)}
      options={LETTERINGS.map((l) => ({
        value: l.value, label: l.label,
        preview: (
          <span className="lt-lettering" data-sample={l.value} aria-hidden="true">
            <b>Your library</b>
            <span>Setup password</span>
          </span>
        ),
      }))} />
  );
}
