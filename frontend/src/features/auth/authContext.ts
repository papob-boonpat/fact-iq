import { createContext } from 'react';
import type { User } from '@/shared/api/types';

export type Session =
  | { status: 'checking' }
  | { status: 'anonymous' }
  | { status: 'error'; message: string }
  | { status: 'authenticated'; user: User };

export interface AuthContextValue {
  session: Session;
  login: (username: string, password: string) => Promise<void>;
  logout: () => void;
  /** Checks the session again after an error. */
  retry: () => void;
}

export const AuthContext = createContext<AuthContextValue | null>(null);
