// frontend/src/hooks/useKeyboardShortcuts.ts
import { useEffect } from 'react';

export interface KeyboardShortcutHandlers {
  onSelectTab?: (tabId: 'engineer' | 'reasons' | 'site' | 'raw') => void;
  onFocusSearch?: () => void;
  onCloseModal?: () => void;
}

export function useKeyboardShortcuts({
  onSelectTab,
  onFocusSearch,
  onCloseModal,
}: KeyboardShortcutHandlers): void {
  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      const activeEl = document.activeElement as HTMLElement | null;
      const isInput =
        activeEl &&
        (activeEl.tagName === 'INPUT' ||
          activeEl.tagName === 'TEXTAREA' ||
          activeEl.tagName === 'SELECT' ||
          activeEl.isContentEditable);

      if (e.key === 'Escape') {
        if (onCloseModal) onCloseModal();
        return;
      }

      if (isInput) return;

      if (e.key === '/') {
        e.preventDefault();
        if (onFocusSearch) onFocusSearch();
        return;
      }

      const keyUpper = e.key.toUpperCase();
      switch (keyUpper) {
        case 'G':
          e.preventDefault();
          if (onSelectTab) onSelectTab('engineer');
          break;
        case 'H':
          e.preventDefault();
          if (onSelectTab) onSelectTab('reasons');
          break;
        case 'S':
          e.preventDefault();
          if (onSelectTab) onSelectTab('site');
          break;
        case 'R':
          e.preventDefault();
          if (onSelectTab) onSelectTab('raw');
          break;
        default:
          break;
      }
    }

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [onSelectTab, onFocusSearch, onCloseModal]);
}
