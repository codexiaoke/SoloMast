import { Notification } from 'electron';

/** Sends native OS notifications and forwards click events to an internal workbench route. */
export class DesktopNotifier {
  constructor(private readonly onActivateRoute: (route?: string) => void) {}

  show(title: string, body: string, route?: string): void {
    if (!Notification.isSupported()) {
      return;
    }
    const notification = new Notification({ title, body });
    notification.on('click', () => {
      this.onActivateRoute(route);
    });
    notification.show();
  }
}
