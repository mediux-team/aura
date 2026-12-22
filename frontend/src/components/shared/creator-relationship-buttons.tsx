import { EyeOff, Heart } from "lucide-react";

import { Button } from "@/components/ui/button";

import { cn } from "@/lib/cn";

import { useCreatorRelationship } from "@/hooks/use-creator-relationship";

// Follow and hide a creator on MediUX. Clicking the one that's on turns it off.
export function CreatorRelationshipButtons({ username, className }: { username: string; className?: string }) {
  const { account, creators, saving, change, signInDialog } = useCreatorRelationship();
  const same = (name?: string) => name?.toLowerCase() === username.toLowerCase();
  const current = creators?.find((creator) => same(creator.username));
  const hidden = current?.hide === true;
  const following = current?.follow === true && !hidden;
  // MediUX doesn't let you follow or hide yourself
  if (same(account?.username)) return null;
  const disabled = saving || account === null || creators === null;

  return (
    <div className={cn("flex flex-wrap gap-2", className)}>
      <Button
        variant="outline"
        size="sm"
        aria-pressed={following}
        disabled={disabled}
        title={following ? `Unfollow ${username} on MediUX` : `Follow ${username} on MediUX`}
        className={cn(
          "h-8 cursor-pointer gap-1.5",
          following && "border-pink-500/40 bg-pink-500/15 text-pink-300 hover:bg-pink-500/25 hover:text-pink-200"
        )}
        onClick={() => change(username, following ? "none" : "follow")}
      >
        <Heart className={cn("h-3.5 w-3.5", following && "fill-current")} />
        {following ? "Following" : "Follow"}
      </Button>
      <Button
        variant="outline"
        size="sm"
        aria-pressed={hidden}
        disabled={disabled}
        title={hidden ? `Stop hiding ${username}` : `Hide ${username}'s sets in aura and on MediUX`}
        className={cn("h-8 cursor-pointer gap-1.5", hidden && "bg-secondary text-muted-foreground")}
        onClick={() => change(username, hidden ? "none" : "hide")}
      >
        <EyeOff className="h-3.5 w-3.5" />
        {hidden ? "Hidden" : "Hide"}
      </Button>
      {signInDialog}
    </div>
  );
}
