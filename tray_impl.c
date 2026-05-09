#include <Cocoa/Cocoa.h>

extern void trayOnShow();
extern void trayOnQuit();

@interface AIUsageTrayDelegate : NSObject
- (void)showPanel:(id)sender;
- (void)quitApp:(id)sender;
@end

@implementation AIUsageTrayDelegate
- (void)showPanel:(id)sender { trayOnShow(); }
- (void)quitApp:(id)sender { trayOnQuit(); }
@end

static AIUsageTrayDelegate *_delegate = nil;
static NSStatusItem *_statusItem = nil;

static void create_tray_on_main_thread() {
    _delegate = [[AIUsageTrayDelegate alloc] init];
    NSStatusBar *bar = [NSStatusBar systemStatusBar];
    _statusItem = [bar statusItemWithLength:NSVariableStatusItemLength];
    _statusItem.button.title = @"\u25C8";
    _statusItem.button.font = [NSFont systemFontOfSize:14 weight:NSFontWeightMedium];

    NSMenu *menu = [[NSMenu alloc] init];
    NSMenuItem *showItem = [[NSMenuItem alloc] initWithTitle:@"Show Panel"
                                                      action:@selector(showPanel:)
                                               keyEquivalent:@""];
    showItem.target = _delegate;
    [menu addItem:showItem];
    [menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"Quit"
                                                      action:@selector(quitApp:)
                                               keyEquivalent:@"q"];
    quitItem.target = _delegate;
    [menu addItem:quitItem];

    _statusItem.menu = menu;
}

void aiusage_create_tray() {
    dispatch_async(dispatch_get_main_queue(), ^{
        create_tray_on_main_thread();
    });
}
