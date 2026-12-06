import { useState } from "react";
import { Loader2 } from "lucide-react";
import type { RequestMediaDetail } from "@/api/types";
import { RequestQualityChoice, type RequestQuality } from "@/components/RequestQualityChoice";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useCreateMediaRequest } from "@/hooks/queries/useRequests";
import { requestInputFromMediaResult } from "@/lib/mediaRequests";
import { useT } from "@/i18n";

interface RequestMovieDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  item: RequestMediaDetail;
}

/** Asks which quality a movie is requested in; opened only for a viewer who has the choice. */
export function RequestMovieDialog({ open, onOpenChange, item }: RequestMovieDialogProps) {
  const t = useT();
  const createRequest = useCreateMediaRequest();
  // Standard unless the viewer picks 4K, and again on every reopen.
  const [quality, setQuality] = useState<RequestQuality>("1080p");
  const close = (next: boolean) => {
    if (!next) setQuality("1080p");
    onOpenChange(next);
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("web.requests.quality.dialogTitle")}</DialogTitle>
          <DialogDescription>
            {t("web.requests.quality.dialogDescription", { title: item.title })}
          </DialogDescription>
        </DialogHeader>
        <RequestQualityChoice value={quality} onChange={setQuality} />
        <DialogFooter>
          <Button variant="outline" onClick={() => close(false)}>
            {t("common.cancel")}
          </Button>
          <Button
            disabled={createRequest.isPending}
            className="gap-2"
            onClick={() =>
              createRequest.mutate(
                { ...requestInputFromMediaResult(item), quality },
                { onSuccess: () => close(false) },
              )
            }
          >
            {createRequest.isPending && <Loader2 className="size-4 animate-spin" />}
            {t("web.requests.request")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
