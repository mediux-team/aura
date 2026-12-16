import { subscribeToDownloadQueue } from "@/services/downloads/queue-stream";

import { useEffect, useState } from "react";

import { cn } from "@/lib/cn";

type JobProgress = { done: number; total: number; finished?: boolean };

// useQueueProgress is how far the downloads running together are, from 0 to 1, or null when nothing is downloading.
// Finished jobs stay counted until the rest finish, so the ring doesn't go backwards.
export function useQueueProgress(enabled: boolean) {
  const [jobs, setJobs] = useState<Record<number, JobProgress>>({});

  useEffect(() => {
    if (!enabled) return;
    const finish = (jobId: number) =>
      setJobs((prev) =>
        prev[jobId] ? { ...prev, [jobId]: { ...prev[jobId], done: prev[jobId].total, finished: true } } : prev
      );
    return subscribeToDownloadQueue({
      onJobProgress: (progress) =>
        setJobs((prev) => ({
          ...prev,
          [progress.job_id]: { done: progress.done + progress.failed, total: progress.total },
        })),
      onJobFinished: (job) => finish(job.id),
      onJobRemoved: (job) => finish(job.id),
      onQueueCleared: () => setJobs({}),
      // Jobs that finished while the stream was closed
      onSnapshot: (jobIds) =>
        setJobs((prev) => Object.fromEntries(Object.entries(prev).filter(([id]) => jobIds.includes(Number(id))))),
    });
  }, [enabled]);

  // Once every job is done the ring shows full for a moment, then goes
  const list = Object.values(jobs);
  const allFinished = list.length > 0 && list.every((job) => job.finished);
  useEffect(() => {
    if (!allFinished) return;
    const timer = setTimeout(() => setJobs({}), 900);
    return () => clearTimeout(timer);
  }, [allFinished]);

  const total = list.reduce((sum, job) => sum + job.total, 0);
  if (total === 0) return null;
  return Math.min(list.reduce((sum, job) => sum + job.done, 0) / total, 1);
}

const RADIUS = 12;
const CIRCUMFERENCE = 2 * Math.PI * RADIUS;

// QueueProgressRing goes round an icon as the downloads finish
export function QueueProgressRing({ progress, className }: { progress: number | null; className?: string }) {
  if (progress === null) return null;
  return (
    <svg
      viewBox="0 0 28 28"
      aria-hidden="true"
      className={cn("pointer-events-none absolute -rotate-90 animate-in fade-in duration-300", className)}
    >
      <circle cx="14" cy="14" r={RADIUS} fill="none" strokeWidth="2" className="stroke-primary/20" />
      <circle
        cx="14"
        cy="14"
        r={RADIUS}
        fill="none"
        strokeWidth="2"
        strokeLinecap="round"
        strokeDasharray={CIRCUMFERENCE}
        strokeDashoffset={CIRCUMFERENCE * (1 - progress)}
        className="stroke-primary transition-[stroke-dashoffset] duration-500 ease-out motion-reduce:transition-none"
      />
    </svg>
  );
}
