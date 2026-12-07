import { useRequestFeatureStatus } from "@/hooks/queries/useRequests";

/**
 * Whether the viewer picks a quality when requesting. The server answers it
 * (setting on, force-dual off, the viewer's playback ceiling allows 4K), so
 * the client never reads the ceiling itself.
 */
export function useRequestQualityChoice(): boolean {
  return useRequestFeatureStatus().data?.quality_choice === true;
}
