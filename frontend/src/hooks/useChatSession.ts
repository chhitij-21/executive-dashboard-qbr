// frontend/src/hooks/useChatSession.ts

import { useState, useEffect, useRef, useCallback } from 'react';
import { API_BASE_URL } from '../config/api';
import { useAuth } from '../context/AuthContext';

export interface ChatSessionOptions {
  role?: string;
}

export interface ChatSessionMessage {
  role: 'user' | 'assistant';
  content: string;
  ts: string;
}

export interface UseChatSessionReturn {
  messages: ChatSessionMessage[];
  sendMessage: (promptText: string) => Promise<void>;
  isStreaming: boolean;
  error: string | null;
  clearChat: () => void;
  sessionId: string;
}

function generateSessionId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return 'session_' + Math.random().toString(36).substring(2, 11);
}

export default function useChatSession(options: ChatSessionOptions = {}): UseChatSessionReturn {
  const { user } = useAuth();
  const userRole = options.role || (user && user.role) || 'guest';

  const [sessionId] = useState<string>(() => generateSessionId());
  const [messages, setMessages] = useState<ChatSessionMessage[]>([]);
  const [isStreaming, setIsStreaming] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  const abortControllerRef = useRef<AbortController | null>(null);

  const clearChat = useCallback(() => {
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
    setMessages([]);
    setError(null);
    setIsStreaming(false);
  }, []);

  const sendMessage = useCallback(
    async (promptText: string) => {
      if (!promptText || typeof promptText !== 'string' || !promptText.trim()) return;
      const cleanPrompt = promptText.trim();

      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
      }

      const controller = new AbortController();
      abortControllerRef.current = controller;

      setError(null);
      setIsStreaming(true);

      const userMessage: ChatSessionMessage = { role: 'user', content: cleanPrompt, ts: new Date().toISOString() };
      const assistantPlaceholder: ChatSessionMessage = { role: 'assistant', content: '', ts: new Date().toISOString() };

      setMessages((prev) => [...prev, userMessage, assistantPlaceholder]);

      try {
        const url = `${API_BASE_URL}/api/v1/chat/stream`;
        const response = await fetch(url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({
            prompt: cleanPrompt,
            sessionId,
            role: userRole,
          }),
          signal: controller.signal,
        });

        if (!response.ok) {
          setError(`HTTP_${response.status}`);
          setIsStreaming(false);
          setMessages((prev) => {
            const newArr = [...prev];
            const last = newArr[newArr.length - 1];
            if (last && last.role === 'assistant') {
              last.content = 'Sorry, the service encountered an HTTP error while processing your query.';
            }
            return newArr;
          });
          return;
        }

        const reader = response.body ? response.body.getReader() : null;
        if (!reader) {
          // Direct JSON fallback
          let json: { answer?: string } | null = null;
          try {
            json = (await response.json()) as { answer?: string };
          } catch {
            json = null;
          }
          const text = json?.answer || 'Response completed.';
          setMessages((prev) => {
            const newArr = [...prev];
            const last = newArr[newArr.length - 1];
            if (last && last.role === 'assistant') {
              last.content = text;
            }
            return newArr;
          });
          setIsStreaming(false);
          return;
        }

        const decoder = new TextDecoder('utf8');
        let buffer = '';

        while (true) {
          const { value, done } = await reader.read();
          if (done) break;

          buffer += decoder.decode(value, { stream: true });
          const lines = buffer.split('\n');
          buffer = lines.pop() || '';

          for (const line of lines) {
            const trimmed = line.trim();
            if (!trimmed || trimmed.startsWith(':')) continue;

            if (trimmed === 'data: [DONE]') {
              setIsStreaming(false);
              break;
            }

            if (trimmed.startsWith('data: ')) {
              try {
                const parsed = JSON.parse(trimmed.slice(6)) as { content?: string; error?: string };
                if (parsed.content) {
                  const contentDelta = parsed.content;
                  setMessages((prev) => {
                    const newArr = [...prev];
                    const last = newArr[newArr.length - 1];
                    if (last && last.role === 'assistant') {
                      last.content += contentDelta;
                    }
                    return newArr;
                  });
                } else if (parsed.error) {
                  setError(parsed.error);
                }
              } catch {
                // Ignore partial JSON parse errors
              }
            }
          }
        }

        setIsStreaming(false);
      } catch (err) {
        if (err instanceof Error && err.name === 'AbortError') {
          setIsStreaming(false);
          return;
        }
        setError('NETWORK_ERROR');
        setIsStreaming(false);
        setMessages((prev) => {
          const newArr = [...prev];
          const last = newArr[newArr.length - 1];
          if (last && last.role === 'assistant' && !last.content) {
            last.content = 'Failed to connect to AI assistant streaming service.';
          }
          return newArr;
        });
      }
    },
    [sessionId, userRole]
  );

  useEffect(() => {
    return () => {
      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
      }
    };
  }, []);

  return {
    messages,
    sendMessage,
    isStreaming,
    error,
    clearChat,
    sessionId,
  };
}
