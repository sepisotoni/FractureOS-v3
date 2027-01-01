/* Render every on-device menu and key developer states with the actual device
 * renderer, in an isolated output directory. See docs/DEVICE-MENU-REVIEW.md. */
#define main fracture_program_main
#include "../device/src/fracture.c"
#undef main
#include <assert.h>

static void put_file(const char *path,const char *text){
 FILE *fp=fopen(path,"w");
 assert(fp);
 assert(fputs(text,fp)>=0);
 assert(!fclose(fp));
}

static void capture(const char *out,const char *name){
 char path[512];
 render();
 snprintf(path,sizeof path,"%s/%s.ppm",out,name);
 assert(!ppm(path));
}
int main(int argc,char **argv){
 char path[512],marker[512],phase[512],settings[512];
 char mode[]="face horizon",reply[128];
 int i,n;
 static const char *names[]={
  "home","apps","timer","timer-custom","stopwatch","alarm","alarm-custom","settings",
  "clock-mode","power","power-confirm","media","now-playing","spotify-options","numeric-editor","information",
  "faces","themes","features","lyrics","weather","weather-hours","weather-days","clock-tools","quick-settings",
  "agenda","quick-presets","quick-settings-more","quiet-hours","wallpaper","settings-clock","settings-display",
  "settings-alerts","settings-system","style-preview",NULL,"gps","wallpaper-style","hub-settings","developer"
 };
 assert(argc==3);
 assets_path=argv[1];
 snprintf(settings,sizeof settings,"%s/settings.cfg",argv[2]); config_path=settings;
 snprintf(marker,sizeof marker,"%s/dev.enable",argv[2]); developer_marker_path=marker;
 snprintf(path,sizeof path,"%s/control",argv[2]); developer_usb_dir=path;
 assert(!mkdir(path,0700)||errno==EEXIST);
 snprintf(phase,sizeof phase,"%s/control/phase",argv[2]);
 load();theme_load();ui_font_load();
 command(mode,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n"));
 wall_override=1767268800;
 assert(!developer_enabled());
 page_open(PAGE_SETTINGS_SYSTEM);assert(page_count()==3);
 capture(argv[2],"settings-system-locked");
 put_file(marker,"FRACTURE-DEV-V1\r\n");
 assert(developer_enabled()&&page_count()==4);
 selected=3;choose();assert(menu==PAGE_DEVELOPER);
 capture(argv[2],"developer-ethernet");
 choose();assert(menu==PAGE_INFO&&info_parent==PAGE_DEVELOPER);
 capture(argv[2],"developer-instructions");
 page_back();assert(menu==PAGE_DEVELOPER);
 put_file(phase,"ready\n"); capture(argv[2],"developer-ready");
 choose();snprintf(phase,sizeof phase,"%s/control/start",argv[2]);assert(!access(phase,F_OK));
 unlink(phase);
 snprintf(phase,sizeof phase,"%s/control/phase",argv[2]);
 put_file(phase,"starting\n");capture(argv[2],"developer-starting");
 put_file(phase,"active\n");capture(argv[2],"developer-active");
 choose();snprintf(phase,sizeof phase,"%s/control/stop",argv[2]);assert(!access(phase,F_OK));
 unlink(phase);
 snprintf(phase,sizeof phase,"%s/control/phase",argv[2]);
 put_file(phase,"restoring\n");capture(argv[2],"developer-restoring");
 put_file(phase,"recovery\n");capture(argv[2],"developer-recovery");
 unlink(phase);
 page_back();assert(menu==PAGE_SETTINGS_SYSTEM&&selected==3);
 for(i=0;i<PAGE_COUNT;i++){
  if(!names[i])continue;
  if(i==PAGE_EDIT){page_open(PAGE_SETTINGS_DISPLAY);selected=1;choose();assert(brightness_editor_open());}
  else if(i==PAGE_FACES||i==PAGE_THEMES||i==PAGE_PRESETS)preview_open(i);
  else page_open(i);
  if(i==PAGE_CONFIRM)pending_power=3;
  if(i==PAGE_STYLE_PREVIEW)preview_style_label="Appearance";
  selected=0;
  if(i==PAGE_INFO)info_text="Prepare a WinUSB trial from the host";
  capture(argv[2],names[i]);
  n=page_count();
  if(n>4&&i!=PAGE_APPS&&i!=PAGE_FACES&&i!=PAGE_THEMES&&i!=PAGE_PRESETS){
   char name[64];
   selected=n-1;snprintf(name,sizeof name,"%s-scroll",names[i]);capture(argv[2],name);
  }
 }
 /* Exercise the same row with both stopwatch actions and the second page
  * of an enabled quiet-hours schedule. */
 page_open(PAGE_WATCH);selected=0;choose();assert(watch_start);
 capture(argv[2],"stopwatch-running");
 choose();assert(!watch_start);page_back();assert(menu==PAGE_CLOCK_TOOLS);
 cfg.quiet_mode=1;page_open(PAGE_QUIET);selected=0;
 capture(argv[2],"quiet-hours-enabled");
 event("tap");event("tap");event("tap");event("tap");assert(selected==4);
 menu_anim_start=0;capture(argv[2],"quiet-hours-enabled-scroll");
 unlink(marker);assert(!developer_enabled());
 page_open(PAGE_SETTINGS_SYSTEM);assert(page_count()==3);
 puts("Developer marker, menu entry, start, stop and return passed");
 return 0;
}
