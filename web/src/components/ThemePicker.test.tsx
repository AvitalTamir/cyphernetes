import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import ThemePicker, { savedTheme } from './ThemePicker';

function Picker() {
  const [theme, setTheme] = useState(savedTheme);
  return <ThemePicker theme={theme} onChange={setTheme} />;
}

test('applies the chosen palette to the entire page and restores it on reload', () => {
  const { unmount } = render(<Picker />);
  for (const name of ['Dark', 'Forest', 'Desert', 'Ocean', 'Autumn', 'Light']) {
    fireEvent.click(screen.getByTitle('Change theme'));
    fireEvent.click(screen.getByRole('button', { name }));
    expect(document.documentElement.dataset.theme).toBe(name.toLowerCase());
    expect(savedTheme()).toBe(name);
  }
  unmount();
  localStorage.setItem('cyphernetes.theme', 'Ocean');
  render(<Picker />);
  expect(screen.getByTitle('Change theme')).toHaveTextContent('Ocean');
  expect(document.documentElement.dataset.theme).toBe('ocean');
});
