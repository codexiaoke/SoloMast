import type { DesktopBridge } from '@solomast/desktop-bridge';
import { createContext, useContext } from 'react';

const DesktopBridgeContext = createContext<DesktopBridge | null>(null);

/** Injects the restricted Electron bridge (or null in standard Web browsers). */
export const DesktopBridgeProvider = DesktopBridgeContext.Provider;

/**
 * Returns the Electron DesktopBridge when running inside @solomast/desktop,
 * or null in standard browser environments so desktop-only controls stay hidden.
 */
export function useDesktopBridge(): DesktopBridge | null {
  return useContext(DesktopBridgeContext);
}
