// posterKey marks a poster with its item, so it can glide between the item's card and page, see poster-glide
export const posterKey = (type: "item" | "collection", ratingKey?: string) =>
  ratingKey ? `${type}:${ratingKey}` : undefined;

// splitPosterKey is the type and rating key of a poster's key
export const splitPosterKey = (key: string) => {
  const split = key.indexOf(":");
  return [key.slice(0, split) as "item" | "collection", key.slice(split + 1)] as const;
};
