import { useOnboardingStore } from "@/lib/stores/global-store-onboarding";
import { useUserPreferencesStore } from "@/lib/stores/global-user-preferences";

// useSavesLocally is whether Save Images Locally is on
export const useSavesLocally = () =>
  useOnboardingStore((state) => !!state.status?.current_setup?.images?.save_images_locally?.enabled);

// useSavesOnly is whether downloads only save the images, as Apply Images to Media Server is off
export function useSavesOnly() {
  const applyImages = useUserPreferencesStore((state) => state.applyImages);
  return useSavesLocally() && !applyImages;
}
