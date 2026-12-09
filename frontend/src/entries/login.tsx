import { createRoot } from 'react-dom/client';
import { message } from 'antd';
import 'antd/dist/reset.css';

import { setupAxios } from '@/api/axios-init';
import { applyDocumentTitle } from '@/utils';
import { readyI18n } from '@/i18n/react';
import { ThemeProvider } from '@/hooks/useTheme';
import { QueryProvider } from '@/api/QueryProvider';
import LoginPage from '@/pages/login/LoginPage';

setupAxios();
applyDocumentTitle();

const messageContainer = document.getElementById('message');
if (messageContainer) {
  message.config({ getContainer: () => messageContainer });
}

readyI18n()
  .catch((err) => {
    console.error('i18n initialization error:', err);
  })
  .then(() => {
    const root = document.getElementById('app');
    if (root) {
      createRoot(root).render(
        <ThemeProvider>
          <QueryProvider>
            <LoginPage />
          </QueryProvider>
        </ThemeProvider>,
      );
    }
  });
