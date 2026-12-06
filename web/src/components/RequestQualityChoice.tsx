import { useId } from "react";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { useT } from "@/i18n";

/** The one quality a request is made for. */
export type RequestQuality = "1080p" | "2160p";

interface RequestQualityChoiceProps {
  value: RequestQuality;
  onChange: (value: RequestQuality) => void;
}

/** Standard (default) or 4K for one request. Render it only while `useRequestQualityChoice()` is true. */
export function RequestQualityChoice({ value, onChange }: RequestQualityChoiceProps) {
  const t = useT();
  const id = useId();
  return (
    <RadioGroup
      value={value}
      onValueChange={(next) => onChange(next === "2160p" ? "2160p" : "1080p")}
      aria-label={t("web.requests.quality.label")}
      className="gap-2"
    >
      {(["1080p", "2160p"] as const).map((quality) => (
        <label key={quality} htmlFor={`${id}-${quality}`} className="flex cursor-pointer gap-3">
          <RadioGroupItem id={`${id}-${quality}`} value={quality} className="mt-0.5" />
          <span className="min-w-0 flex-1 text-sm">
            <span className="block font-medium">
              {quality === "1080p"
                ? t("web.requests.quality.standard")
                : t("web.requests.quality.uhd")}
            </span>
            <span className="text-muted-foreground block text-xs">
              {quality === "1080p"
                ? t("web.requests.quality.standardHint")
                : t("web.requests.quality.uhdHint")}
            </span>
          </span>
        </label>
      ))}
    </RadioGroup>
  );
}
