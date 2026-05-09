import { useState, useEffect, useCallback } from "react";
import type { ProviderStatus } from "../types";
import { GetAll, Refresh } from "../../wailsjs/go/main/App";
import { EventsOn, EventsOff } from "../../wailsjs/runtime/runtime";

export function useUsage() {
  const [statuses, setStatuses] = useState<ProviderStatus[]>([]);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);
  const [isRefreshing, setIsRefreshing] = useState(false);

  const load = useCallback(async () => {
    try {
      const data = await GetAll();
      setStatuses(data as ProviderStatus[]);
      setLastUpdated(new Date());
    } catch (e) {
      console.error("Failed to load usage:", e);
    }
  }, []);

  useEffect(() => {
    load();
    EventsOn("usage:updated", (data: ProviderStatus[]) => {
      setStatuses(data as ProviderStatus[]);
      setLastUpdated(new Date());
      setIsRefreshing(false);
    });
    return () => {
      EventsOff("usage:updated");
    };
  }, [load]);

  const refresh = useCallback(async () => {
    setIsRefreshing(true);
    try {
      await Refresh();
    } catch (e) {
      console.error("Refresh failed:", e);
      setIsRefreshing(false);
    }
  }, []);

  return { statuses, lastUpdated, isRefreshing, refresh };
}
