import { formatTimeAgo } from "@/helper/format-date-last-updates";
import { formatDownloadSize } from "@/helper/format-download-size";
import { makePlural } from "@/helper/make_plural";
import {
  CancelDuplicateImagesScan,
  type DuplicateImage,
  type DuplicateImages,
  GetDuplicateImages,
  RemoveDuplicateImages,
  ScanDuplicateImages,
} from "@/services/mediaserver/duplicate-images";
import { ChevronRight, Folder, ImageIcon, RefreshCcw, SearchCheck, TriangleAlert } from "lucide-react";
import { toast } from "sonner";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { showProgressToast } from "@/components/layout/background-tasks";
import { TaskProgress } from "@/components/shared/collection-suggestions-modal";
import { ConfirmDestructiveDialogActionButton } from "@/components/shared/dialog-destructive-action";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";
import { useRunningTask, useShowTaskProgress, useTask, useTasksStore } from "@/lib/stores/global-store-tasks";

// A folder in the tree, with every duplicate under it
interface FolderNode {
  key: string;
  name: string;
  folders: FolderNode[];
  files: DuplicateImage[];
  paths: string[]; // Every duplicate under it
  size: number; // Bytes of every duplicate under it
}

// buildTree groups the duplicates by root, then folder. A folder with only one folder in it is shown with it, like Show / Season 01.
const buildTree = (images: DuplicateImage[]): FolderNode[] => {
  const newNode = (key: string, name: string): FolderNode => ({
    key,
    name,
    folders: [],
    files: [],
    paths: [],
    size: 0,
  });
  const roots: FolderNode[] = [];
  const byKey = new Map<string, FolderNode>();
  const child = (parent: FolderNode | null, key: string, name: string) => {
    let node = byKey.get(key);
    if (!node) {
      node = newNode(key, name);
      byKey.set(key, node);
      (parent ? parent.folders : roots).push(node);
    }
    return node;
  };
  for (const image of images) {
    const rootName = image.root || "Images";
    let node = child(null, rootName, rootName);
    const chain = [node];
    for (const part of image.folder ? image.folder.split("/") : []) {
      node = child(node, `${node.key}/${part}`, part);
      chain.push(node);
    }
    node.files.push(image);
    for (const folder of chain) {
      folder.paths.push(image.path);
      folder.size += image.size;
    }
  }
  const tidy = (node: FolderNode): FolderNode => {
    let folders = node.folders.map(tidy);
    // A folder with nothing but one folder in it shows them as one
    folders = folders.map((folder) =>
      folder.files.length === 0 && folder.folders.length === 1
        ? { ...folder.folders[0], name: `${folder.name} / ${folder.folders[0].name}` }
        : folder
    );
    folders.sort((a, b) => a.name.localeCompare(b.name));
    return { ...node, folders, files: [...node.files].sort((a, b) => a.name.localeCompare(b.name)) };
  };
  return roots.map(tidy).sort((a, b) => a.name.localeCompare(b.name));
};

// Why a file is a duplicate, like "Replaced by poster.png"
const reasonText = (image: DuplicateImage) =>
  image.reason === "old_titlecard"
    ? `Its episode file was replaced by ${image.replaced_by}`
    : `Replaced by ${image.replaced_by}`;

const countText = (count: number, size: number) =>
  `${count.toLocaleString()} ${makePlural(count, "file")} · ${formatDownloadSize(size)}`;

interface TreeProps {
  selected: Set<string>;
  expanded: Set<string>;
  disabled: boolean;
  onToggleExpanded: (key: string) => void;
  onSelect: (paths: string[], selected: boolean) => void;
}

// A folder's row, then its folders and files when it's open
function FolderRow({ node, depth, ...props }: TreeProps & { node: FolderNode; depth: number }) {
  const { selected, expanded, disabled, onToggleExpanded, onSelect } = props;
  const selectedCount = node.paths.filter((p) => selected.has(p)).length;
  const checked = selectedCount === 0 ? false : selectedCount === node.paths.length ? true : "indeterminate";
  const open = expanded.has(node.key);
  return (
    <>
      <div
        className="flex items-center gap-2 rounded-md py-1.5 pr-2 hover:bg-secondary/50"
        style={{ paddingLeft: `${depth * 16 + 4}px` }}
      >
        <Checkbox
          checked={checked}
          onCheckedChange={() => onSelect(node.paths, checked !== true)}
          disabled={disabled}
          aria-label={`Select ${node.name}`}
        />
        <button
          type="button"
          className="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left text-sm"
          onClick={() => onToggleExpanded(node.key)}
          aria-expanded={open}
        >
          <ChevronRight
            className={cn("h-4 w-4 shrink-0 text-muted-foreground transition-transform", open && "rotate-90")}
          />
          <Folder className="h-4 w-4 shrink-0 text-muted-foreground" />
          <span className="min-w-0 truncate font-medium" title={node.name}>
            {node.name}
          </span>
          <span className="ml-auto shrink-0 pl-2 text-xs text-muted-foreground tabular-nums">
            {countText(node.paths.length, node.size)}
          </span>
        </button>
      </div>
      {open && (
        <>
          {node.folders.map((folder) => (
            <FolderRow key={folder.key} node={folder} depth={depth + 1} {...props} />
          ))}
          {node.files.map((image) => (
            <label
              key={image.path}
              className="flex cursor-pointer items-start gap-2 rounded-md py-1.5 pr-2 hover:bg-secondary/50"
              style={{ paddingLeft: `${(depth + 1) * 16 + 4}px` }}
            >
              <Checkbox
                className="mt-0.5"
                checked={selected.has(image.path)}
                onCheckedChange={(on) => onSelect([image.path], on === true)}
                disabled={disabled}
              />
              <ImageIcon className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-mono text-xs [overflow-wrap:anywhere]">{image.name}</span>
                <span className="text-xs text-muted-foreground [overflow-wrap:anywhere]">
                  {reasonText(image)} · saved {formatTimeAgo(image.saved_at * 1000)}
                </span>
              </span>
              <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                {formatDownloadSize(image.size)}
              </span>
            </label>
          ))}
        </>
      )}
    </>
  );
}

interface DuplicateImagesModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

// Finds images aura saved that a newer one replaced, and removes the ones you pick
export function DuplicateImagesModal({ open, onOpenChange }: DuplicateImagesModalProps) {
  const [data, setData] = useState<DuplicateImages | null>(null);
  const [loadError, setLoadError] = useState("");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [scanTaskId, setScanTaskId] = useState<string | null>(null);
  const [removing, setRemoving] = useState(false);

  const runningScan = useRunningTask("duplicate_images");
  const scanTask = useTask(scanTaskId) ?? runningScan;
  const scanning = scanTask?.running ?? false;

  // Every duplicate starts picked, the ones already shown keep their choice
  const shownPaths = useRef<Set<string>>(new Set());
  const load = useCallback(async () => {
    const response = await GetDuplicateImages();
    if (response.status === "error" || !response.data) {
      setLoadError(response.error?.message || "Unknown error");
      return;
    }
    setLoadError("");
    setData(response.data);
    if (response.data.scan) setScanTaskId(response.data.scan.id);
    const paths = response.data.images.map((image) => image.path);
    // The update runs later, so it reads the paths shown before this load
    const shownBefore = shownPaths.current;
    shownPaths.current = new Set(paths);
    setSelected((prev) => new Set(paths.filter((p) => prev.has(p) || !shownBefore.has(p))));
  }, []);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  // The scan's progress is in a notification while this is closed
  useShowTaskProgress("duplicate_images", open);
  useEffect(() => {
    const scan = Object.values(useTasksStore.getState().tasks).find(
      (task) => task.kind === "duplicate_images" && task.running
    );
    if (!scan) return;
    if (open) toast.dismiss(scan.id);
    else showProgressToast(scan);
  }, [open]);

  // The duplicates are read again when a scan finishes
  const scanRunning = useRef(false);
  useEffect(() => {
    if (scanRunning.current && !scanning) void load();
    scanRunning.current = scanning;
  }, [scanning, load]);

  const startScan = async () => {
    const response = await ScanDuplicateImages();
    if (response.status === "error" || !response.data) {
      toast.error("Couldn't start the scan", { description: response.error?.message });
      return;
    }
    setScanTaskId(response.data.task.id);
  };

  const [cancelling, setCancelling] = useState(false);
  const cancelScan = async () => {
    setCancelling(true);
    const response = await CancelDuplicateImagesScan();
    setCancelling(false);
    if (response.status === "error") {
      toast.error("Couldn't cancel the scan", { description: response.error?.message });
    }
  };

  const images = useMemo(() => data?.images ?? [], [data]);
  const tree = useMemo(() => buildTree(images), [images]);
  const totalSize = images.reduce((sum, image) => sum + image.size, 0);
  const selectedImages = images.filter((image) => selected.has(image.path));
  const selectedSize = selectedImages.reduce((sum, image) => sum + image.size, 0);
  const allSelected = images.length > 0 && selectedImages.length === images.length;

  // With one root it starts open
  useEffect(() => {
    if (tree.length === 1) setExpanded((prev) => (prev.has(tree[0].key) ? prev : new Set([...prev, tree[0].key])));
  }, [tree]);

  const toggleExpanded = (key: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });

  const select = (paths: string[], on: boolean) =>
    setSelected((prev) => {
      const next = new Set(prev);
      for (const p of paths) {
        if (on) next.add(p);
        else next.delete(p);
      }
      return next;
    });

  const removeSelected = async () => {
    setRemoving(true);
    const response = await RemoveDuplicateImages(selectedImages.map((image) => image.path));
    setRemoving(false);
    if (response.status === "error" || !response.data) {
      toast.error("Couldn't remove the images", { description: response.error?.message });
      return;
    }
    const { removed, freed, skipped, failed } = response.data;
    const notRemoved = Object.keys(skipped).length + Object.keys(failed).length;
    const title = `Removed ${removed.length.toLocaleString()} ${makePlural(removed.length, "image")}, ${formatDownloadSize(freed)} freed`;
    const description =
      notRemoved > 0
        ? `${notRemoved} ${notRemoved === 1 ? "wasn't" : "weren't"} removed, ${[...Object.values(skipped), ...Object.values(failed)][0]}`
        : undefined;
    if (Object.keys(failed).length > 0) toast.warning(title, { description });
    else toast.success(title, { description });
    void load();
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90dvh] flex-col gap-4 max-sm:max-h-[95dvh] max-sm:max-w-[calc(100%-1rem)] max-sm:gap-3 max-sm:p-4 sm:max-w-[720px]">
        <DialogHeader>
          <DialogTitle>Duplicate Images</DialogTitle>
          {/* Only for screen readers on phones, to leave room for the folders */}
          <DialogDescription className="max-sm:sr-only">
            Images aura saved that a newer one replaced: the same image with another file type, like poster.jpg after a
            new poster.png, and titlecards for episode files that were replaced. Only images aura saved are listed,
            never your own.
          </DialogDescription>
        </DialogHeader>

        {loadError ? (
          <p className="text-sm text-destructive">{loadError}</p>
        ) : !data ? (
          <div className="flex flex-col gap-2">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-9 w-full rounded-md" />
            ))}
          </div>
        ) : scanning && scanTask ? (
          <div className="flex flex-col gap-3 rounded-lg border p-4">
            <TaskProgress task={{ ...scanTask, step: scanTask.step || "Scanning folders" }} label="Scanning" />
            <p className="text-xs text-muted-foreground">
              {scanTask.done.toLocaleString()} {makePlural(scanTask.done, "folder")} scanned. Only image files are
              opened. You can close this, aura tells you when it&apos;s done.
            </p>
            <Button
              variant="outline"
              size="sm"
              className="cursor-pointer self-end"
              onClick={() => void cancelScan()}
              disabled={cancelling}
            >
              {cancelling ? "Cancelling..." : "Cancel scan"}
            </Button>
          </div>
        ) : !data.scanned_at ? (
          <div className="flex flex-col items-center gap-3 rounded-lg border p-6 text-center">
            <SearchCheck className="h-6 w-6 text-muted-foreground" />
            <p className="text-sm text-muted-foreground">
              Scan the folders aura saves images in to find the duplicates. It runs in the background, so you can come
              back when it&apos;s done.
            </p>
            <Button className="cursor-pointer" onClick={() => void startScan()}>
              Scan
            </Button>
          </div>
        ) : (
          <>
            <div className="flex items-center justify-between gap-3 text-xs text-muted-foreground">
              <span>
                Scanned {formatTimeAgo(data.scanned_at)} · {data.folders_scanned.toLocaleString()}{" "}
                {makePlural(data.folders_scanned, "folder")}
                {images.length > 0 && <span className="max-sm:hidden"> · {countText(images.length, totalSize)}</span>}
              </span>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 cursor-pointer gap-1.5 text-xs"
                onClick={() => void startScan()}
                disabled={removing}
              >
                <RefreshCcw className="h-3.5 w-3.5" />
                Scan again
              </Button>
            </div>

            {data.unreadable.length > 0 && (
              <div className="flex items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-2.5 text-xs">
                <TriangleAlert className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
                <span className="[overflow-wrap:anywhere]">
                  aura couldn&apos;t read {data.unreadable.length === 1 ? "this folder" : "these folders"}, so{" "}
                  {data.unreadable.length === 1 ? "it wasn't" : "they weren't"} scanned:{" "}
                  <span className="font-mono">{data.unreadable.join(", ")}</span>
                </span>
              </div>
            )}

            {images.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">No duplicate images found.</p>
            ) : (
              <div className="flex min-h-0 flex-col gap-1">
                <label className="flex cursor-pointer items-center gap-2 px-1 pb-1 text-sm">
                  <Checkbox
                    checked={allSelected ? true : selectedImages.length > 0 ? "indeterminate" : false}
                    onCheckedChange={() =>
                      select(
                        images.map((image) => image.path),
                        !allSelected
                      )
                    }
                    disabled={removing}
                  />
                  <span>
                    Select all {images.length.toLocaleString()} {makePlural(images.length, "image")}
                  </span>
                </label>
                <div className="-mx-1 min-h-0 overflow-y-auto rounded-md border px-1 py-1">
                  {tree.map((node) => (
                    <FolderRow
                      key={node.key}
                      node={node}
                      depth={0}
                      selected={selected}
                      expanded={expanded}
                      disabled={removing}
                      onToggleExpanded={toggleExpanded}
                      onSelect={select}
                    />
                  ))}
                </div>
              </div>
            )}
          </>
        )}

        {/* Side by side on phones too */}
        <DialogFooter className="max-sm:flex-row">
          <Button variant="outline" className="cursor-pointer max-sm:flex-1" onClick={() => onOpenChange(false)}>
            Close
          </Button>
          {data?.scanned_at && !scanning && images.length > 0 && (
            <ConfirmDestructiveDialogActionButton
              onConfirm={() => void removeSelected()}
              title={`Remove ${selectedImages.length.toLocaleString()} ${makePlural(selectedImages.length, "image")}?`}
              description={`They can't be recovered, and ${formatDownloadSize(selectedSize)} is freed. Each one is checked again first, and kept if the newer image is gone.`}
              confirmText="Remove"
              cancelText="Cancel"
              variant="destructive"
              disabled={selectedImages.length === 0 || removing}
              className="cursor-pointer max-sm:flex-1"
            >
              {removing
                ? "Removing..."
                : `Remove ${selectedImages.length > 0 ? `${selectedImages.length.toLocaleString()} ` : ""}${makePlural(selectedImages.length || 2, "image")}`}
            </ConfirmDestructiveDialogActionButton>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
