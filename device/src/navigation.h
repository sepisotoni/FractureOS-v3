/* Small page model. A numeric editor is entered explicitly before taps change values. */
enum {PAGE_CLOCK, PAGE_APPS, PAGE_TIMER, PAGE_TIMER_CUSTOM, PAGE_WATCH, PAGE_ALARM,
 PAGE_ALARM_CUSTOM, PAGE_SETTINGS, PAGE_MODES, PAGE_POWER, PAGE_CONFIRM, PAGE_MEDIA,
 PAGE_PLAYER, PAGE_MEDIA_MORE, PAGE_EDIT, PAGE_INFO, PAGE_FACES, PAGE_THEMES, PAGE_FEATURES,PAGE_LYRICS,PAGE_WEATHER,PAGE_WEATHER_HOURS,PAGE_WEATHER_DAYS,PAGE_CLOCK_TOOLS,PAGE_QUICK,PAGE_AGENDA,PAGE_PRESETS,PAGE_QUICK_MORE,PAGE_QUIET,PAGE_WALLPAPER,
 PAGE_SETTINGS_CLOCK, PAGE_SETTINGS_DISPLAY, PAGE_SETTINGS_ALERTS, PAGE_SETTINGS_SYSTEM, PAGE_STYLE_PREVIEW, PAGE_GPS=36, PAGE_HUB_WALLPAPER, PAGE_HUB_AUDIO, PAGE_DEVELOPER, PAGE_COUNT};

enum {SETTING_OPEN, SETTING_PREVIEW, SETTING_BRIGHTNESS, SETTING_OFFSET, SETTING_APPEARANCE,
 SETTING_HOLD, SETTING_MENU_TIMEOUT, SETTING_NOTICE_TIME, SETTING_HOUR_ONLY, SETTING_CONTRAST, SETTING_CLOCK_FORMAT};
typedef struct {const char *label; int symbol, page, action;} SettingsRow;
typedef struct {const char *label; int symbol, page;} AppEntry;
static const AppEntry app_entries[]={
 {"Home",9,PAGE_CLOCK},{"Clock",0,PAGE_CLOCK_TOOLS},
 {"Agenda",ICON_CALENDAR,PAGE_AGENDA},{"Media",11,PAGE_MEDIA},
 {"Weather",ICON_FORECAST,PAGE_WEATHER},{"GPS",ICON_PIN,PAGE_GPS},
 {"Settings",12,PAGE_SETTINGS}
};

static const SettingsRow *settings_rows(int page,int *count){
 static const SettingsRow root[]={
  {"Clock",0,PAGE_SETTINGS_CLOCK,SETTING_OPEN},
  {"Display",ICON_MONITOR,PAGE_SETTINGS_DISPLAY,SETTING_OPEN},
  {"Apps & alerts",ICON_BELL,PAGE_SETTINGS_ALERTS,SETTING_OPEN},
  {"System",12,PAGE_SETTINGS_SYSTEM,SETTING_OPEN}
 };
 static const SettingsRow clock[]={
  {"Clock mode",0,PAGE_MODES,SETTING_OPEN},
  {"Faces",0,PAGE_FACES,SETTING_PREVIEW},
  {"Clock format",0,0,SETTING_CLOCK_FORMAT},
  {"Time zone",ICON_GLOBE,0,SETTING_OFFSET},
  {"Hour only at :00",0,0,SETTING_HOUR_ONLY},
  {"Quick presets",ICON_SLIDERS,PAGE_PRESETS,SETTING_PREVIEW}
 };
 static const SettingsRow display[]={
  {"Wallpaper",ICON_PICTURE,PAGE_WALLPAPER,SETTING_OPEN},
  {"Brightness",6,0,SETTING_BRIGHTNESS},
  {"Themes",ICON_PALETTE,PAGE_THEMES,SETTING_PREVIEW},
  {"Appearance",2,0,SETTING_APPEARANCE},
  {"Wallpaper contrast",ICON_CONTRAST,0,SETTING_CONTRAST},
  {"Wallpaper style",ICON_SLIDERS,PAGE_HUB_WALLPAPER,SETTING_OPEN}
 };
 static const SettingsRow alerts[]={
  {"Quiet hours",2,PAGE_QUIET,SETTING_OPEN},
  {"Notification time",ICON_BELL,0,SETTING_NOTICE_TIME},
  {"Features",ICON_SLIDERS,PAGE_FEATURES,SETTING_OPEN},
  {"Hub settings",ICON_SLIDERS,PAGE_HUB_AUDIO,SETTING_OPEN}
 };
 static const SettingsRow system[]={
  {"Menu timeout",ICON_HOURGLASS,0,SETTING_MENU_TIMEOUT},
  {"Hold indicator",6,0,SETTING_HOLD},
  {"Power",13,PAGE_POWER,SETTING_OPEN},
  {"Developer",ICON_CODE,PAGE_DEVELOPER,SETTING_OPEN}
 };
 switch(page){
 case PAGE_SETTINGS:*count=sizeof root/sizeof root[0];return root;
 case PAGE_SETTINGS_CLOCK:*count=sizeof clock/sizeof clock[0];return clock;
 case PAGE_SETTINGS_DISPLAY:*count=sizeof display/sizeof display[0];return display;
 case PAGE_SETTINGS_ALERTS:*count=sizeof alerts/sizeof alerts[0];return alerts;
 case PAGE_SETTINGS_SYSTEM:*count=(int)(sizeof system/sizeof system[0])-!developer_enabled();return system;
 default:*count=0;return NULL;
 }
}

static int weather_page(int page){return page>=PAGE_WEATHER&&page<=PAGE_WEATHER_DAYS;}
static int notice_overlay_allowed(void){return menu==PAGE_CLOCK||menu==PAGE_PLAYER||menu==PAGE_LYRICS||menu==PAGE_AGENDA||weather_page(menu);}
static int saved_selection[PAGE_COUNT],edit_parent,info_parent,edit_field,edit_value,edit_min,edit_max,edit_step;
static int hub_settings_page(int page){return page==PAGE_HUB_WALLPAPER||page==PAGE_HUB_AUDIO;}
static int hub_settings_open(void){return hub_settings_page(menu)||(menu==PAGE_EDIT&&hub_settings_page(edit_parent));}
static int settings_parent=PAGE_APPS,preview_parent,quiet_parent=PAGE_SETTINGS_ALERTS;
static int custom_timer[3]={0,25,0},custom_alarm[2]={7,0},pending_power;
static double watch_lap;
static const char *edit_label="Value",*info_text="";
static void power_action(int action);
static const char *face_names[]={"nunito","neon","roboto","ubuntu","numerals-duo","weather-blue","blue-outline","aqua","sunset","lavender","horizon"};
static const char *theme_names[]={"midnight","teal","amber","blue"};
static const struct {const char *face,*theme,*label;int layout;} clock_presets[]={
 {"blue-outline","blue","Blue outline",1},{"sunset","amber","Sunset",1},
 {"aqua","teal","Aqua",2},{"neon","midnight","Neon",2}
};
static int preview_style;
static const char *preview_style_label;
static Face preview_face_model;
static Theme preview_theme_model;
static unsigned char *preview_face_pixels;
static int preview_face_ready,preview_theme_ready;

static void preview_cancel(void){
 free(preview_face_pixels);preview_face_pixels=NULL;
 preview_face_ready=preview_theme_ready=0;
}
static void preview_next(void){
 Settings saved=cfg;
 preview_cancel();
 if(menu==PAGE_FACES||menu==PAGE_PRESETS){
  Face active_face=face;
  unsigned char *active_pixels=face_pixels;
  unsigned long active_hash=atlas_hash;
  int active_ready=face_ready;
  const char *name=menu==PAGE_FACES?face_names[selected]:clock_presets[selected].face;
  strcpy(cfg.face,name);
  face_pixels=NULL;
  if(face_load()){
   preview_face_model=face;
   preview_face_pixels=face_pixels;
   preview_face_ready=1;
  }
  face=active_face;face_pixels=active_pixels;atlas_hash=active_hash;face_ready=active_ready;
  if(preview_face_ready&&menu==PAGE_PRESETS)face_layout(&preview_face_model,clock_presets[selected].layout);
 }
 if(menu==PAGE_THEMES||menu==PAGE_PRESETS){
  Theme active_theme=theme;
  strcpy(cfg.theme_name,menu==PAGE_THEMES?theme_names[selected]:clock_presets[selected].theme);
  if(theme_load()){
   preview_theme_model=theme;
   preview_theme_ready=1;
  }
  theme=active_theme;
 }
 cfg=saved;
}
static int style_option(void){
 static const int formats[]={0,12,24};
 return preview_style==SETTING_CLOCK_FORMAT?formats[selected]:selected;
}
static void apply_style_option(void){
 if(preview_style==SETTING_APPEARANCE)cfg.appearance=style_option();
 else if(preview_style==SETTING_CLOCK_FORMAT)cfg.clock_format=style_option();
 else cfg.wallpaper_contrast=style_option();
}

static const char *page_title(void){switch(menu){case PAGE_APPS:return "Apps";case PAGE_CLOCK_TOOLS:return "Clock";case PAGE_QUICK:case PAGE_QUICK_MORE:return "Quick settings";case PAGE_QUIET:return "Quiet hours";case PAGE_TIMER:return "Timer";case PAGE_TIMER_CUSTOM:return "Custom timer";case PAGE_WATCH:return "Stopwatch";case PAGE_ALARM:return "Alarm";case PAGE_ALARM_CUSTOM:return "Custom alarm";case PAGE_SETTINGS:return "Settings";case PAGE_SETTINGS_CLOCK:return "Clock";case PAGE_SETTINGS_DISPLAY:return "Display";case PAGE_SETTINGS_ALERTS:return "Apps & alerts";case PAGE_SETTINGS_SYSTEM:return "System";case PAGE_WALLPAPER:return "Wallpaper";case PAGE_HUB_WALLPAPER:return "Wallpaper style";case PAGE_HUB_AUDIO:return "Hub settings";case PAGE_DEVELOPER:return "Developer";case PAGE_FACES:return "Faces";case PAGE_THEMES:return "Themes";case PAGE_FEATURES:return "Features";case PAGE_MODES:return "Clock mode";case PAGE_POWER:return "Power";case PAGE_CONFIRM:return pending_power==1?"Suspend?":pending_power==2?"Restart?":"Shut down?";case PAGE_MEDIA:return "Media";case PAGE_MEDIA_MORE:return "Spotify options";case PAGE_AGENDA:return "Agenda";case PAGE_PRESETS:return "Quick presets";case PAGE_EDIT:return edit_label;default:return "Information";}}
static int page_count(void){int count;if(settings_rows(menu,&count))return count;switch(menu){case PAGE_APPS:return sizeof app_entries/sizeof app_entries[0];case PAGE_CLOCK_TOOLS:return 4;case PAGE_QUICK:case PAGE_QUICK_MORE:return 4;case PAGE_QUIET:return cfg.quiet_mode?6:2;case PAGE_AGENDA:return agenda_count?agenda_count:1;case PAGE_PRESETS:return sizeof clock_presets/sizeof clock_presets[0];case PAGE_STYLE_PREVIEW:return preview_style==SETTING_CONTRAST?2:3;case PAGE_WEATHER:return 3;case PAGE_WEATHER_HOURS:return forecast?forecast->nhours:1;case PAGE_WEATHER_DAYS:return forecast?forecast->ndays:1;case PAGE_TIMER:return 6;case PAGE_TIMER_CUSTOM:return 4;case PAGE_WATCH:return 4;case PAGE_ALARM:return 5;case PAGE_ALARM_CUSTOM:return 3;case PAGE_HUB_WALLPAPER:return 4;case PAGE_HUB_AUDIO:return 2;case PAGE_DEVELOPER:return 2;case PAGE_WALLPAPER:return 4+wallpaper_option_count;case PAGE_FACES:return sizeof face_names/sizeof face_names[0];case PAGE_THEMES:return 4;case PAGE_FEATURES:return 4;case PAGE_MODES:return 3;case PAGE_POWER:return 3;case PAGE_CONFIRM:return pending_power==3?3:2;case PAGE_MEDIA:return 1;case PAGE_PLAYER:return 5;case PAGE_MEDIA_MORE:return 3;default:return 1;}}
static void page_open(int page){menu_activity=mono();if(menu==PAGE_GPS&&page!=PAGE_GPS)gps_close_page();if(page==PAGE_GPS&&menu!=PAGE_GPS)gps_open_page();if(page!=PAGE_LYRICS)lyrics_release();else if(menu!=PAGE_LYRICS){lyrics_reset("Looking up lyrics...");lyrics_page=0;lyrics_generation++;}
 if(page==PAGE_SETTINGS&&(menu==PAGE_APPS||menu==PAGE_QUICK||menu==PAGE_QUICK_MORE))settings_parent=menu;
 if(page==PAGE_QUIET&&(menu==PAGE_QUICK||menu==PAGE_SETTINGS_ALERTS))quiet_parent=menu;
 if(page!=PAGE_WALLPAPER)wallpaper_gallery_release();
 if(page!=PAGE_FACES&&page!=PAGE_THEMES&&page!=PAGE_PRESETS)preview_cancel();
 if(page==PAGE_WALLPAPER&&menu!=PAGE_WALLPAPER){
  if(!++wallpaper_gallery_generation)wallpaper_gallery_generation=1;
  wallpaper_options_ready=wallpaper_option_count=0;
  if(!wallpaper_request[0])wallpaper_result[0]=0;
 }if(weather_page(page)){if(!forecast)forecast_load();}else forecast_release();if(page==PAGE_INFO&&menu!=PAGE_INFO)info_parent=menu;if(menu>=0&&menu<PAGE_COUNT)saved_selection[menu]=selected;menu=page;selected=page>=0&&page<PAGE_COUNT?saved_selection[page]:0;if(selected>=page_count())selected=0;if(page==PAGE_CONFIRM)selected=0;menu_anim_start=0;if(page!=PAGE_PLAYER)media_release_art();dirty=1;}
static void preview_open(int page){
 int i;
 preview_parent=menu;
 page_open(page);
 if(page==PAGE_FACES)
  for(i=0;i<page_count();i++)if(!strcmp(cfg.face,face_names[i])){selected=i;break;}
 if(page==PAGE_THEMES)
  for(i=0;i<page_count();i++)if(!strcmp(cfg.theme_name,theme_names[i])){selected=i;break;}
 preview_next();
}
static void page_back(void){
 switch(menu){
 case PAGE_FACES:case PAGE_THEMES:page_open(preview_parent);break;
 case PAGE_SETTINGS:page_open(settings_parent);break;
 case PAGE_SETTINGS_CLOCK:case PAGE_SETTINGS_DISPLAY:case PAGE_SETTINGS_ALERTS:case PAGE_SETTINGS_SYSTEM:
  page_open(PAGE_SETTINGS);break;
 case PAGE_PRESETS:page_open(PAGE_SETTINGS_CLOCK);break;
 case PAGE_STYLE_PREVIEW:page_open(preview_parent);break;
 case PAGE_MODES:page_open(PAGE_SETTINGS_CLOCK);break;
 case PAGE_WALLPAPER:case PAGE_HUB_WALLPAPER:page_open(PAGE_SETTINGS_DISPLAY);break;
 case PAGE_FEATURES:case PAGE_HUB_AUDIO:page_open(PAGE_SETTINGS_ALERTS);break;
 case PAGE_QUIET:page_open(quiet_parent);break;
 case PAGE_POWER:case PAGE_DEVELOPER:page_open(PAGE_SETTINGS_SYSTEM);break;
 case PAGE_WEATHER_HOURS:case PAGE_WEATHER_DAYS:page_open(PAGE_WEATHER);break;
 case PAGE_GPS:case PAGE_WEATHER:case PAGE_AGENDA:case PAGE_CLOCK_TOOLS:page_open(PAGE_APPS);break;
 case PAGE_CLOCK:break;
 case PAGE_APPS:case PAGE_QUICK:page_open(PAGE_CLOCK);break;
 case PAGE_QUICK_MORE:page_open(PAGE_QUICK);break;
 case PAGE_TIMER:case PAGE_WATCH:case PAGE_ALARM:page_open(PAGE_CLOCK_TOOLS);break;
 case PAGE_TIMER_CUSTOM:page_open(PAGE_TIMER);break;
 case PAGE_ALARM_CUSTOM:page_open(PAGE_ALARM);break;
 case PAGE_CONFIRM:page_open(PAGE_POWER);break;
 case PAGE_PLAYER:page_open(PAGE_MEDIA);break;
 case PAGE_LYRICS:page_open(PAGE_MEDIA_MORE);break;
 case PAGE_MEDIA_MORE:page_open(PAGE_PLAYER);break;
 case PAGE_EDIT:page_open(edit_parent);break;
 case PAGE_INFO:page_open(info_parent);break;
 default:page_open(PAGE_APPS);break;
 }
}
static void editor(int field,const char *label,int value,int lo,int hi,int step){edit_parent=menu;edit_field=field;edit_label=label;edit_value=value;edit_min=lo;edit_max=hi;edit_step=step;page_open(PAGE_EDIT);}
static void settings_commit(Settings old){if(memcmp(&old,&cfg,sizeof cfg)&&save())cfg=old;if(notifications_muted())notice_clear();brightness();dirty=1;}
static void watch_toggle(void){if(watch_start){watch_elapsed+=mono()-watch_start;watch_start=0;}else watch_start=mono();}
static void apply_device_preset(int index){
 Settings old=cfg;Face next;
 strcpy(cfg.face,clock_presets[index].face);strcpy(cfg.theme_name,clock_presets[index].theme);
 if(save()){cfg=old;info_text="Preset settings could not be saved";page_open(PAGE_INFO);return;}
 if(!face_load()){
  cfg=old;if(save())info_text="Preset failed; restoring settings also failed";else info_text="Preset face is unavailable";
  face_load();theme_load();page_open(PAGE_INFO);return;
 }
 if(!theme_load()){
  cfg=old;if(save())info_text="Preset failed; restoring settings also failed";else info_text="Preset theme is unavailable";
  face_load();theme_load();page_open(PAGE_INFO);return;
 }
 next=face;face_layout(&next,clock_presets[index].layout);
 if(!face_save(&next)){
  cfg=old;if(save())info_text="Preset failed; restoring settings also failed";else info_text="Preset layout could not be saved";
  face_load();theme_load();page_open(PAGE_INFO);return;
 }
 face=next;page_open(PAGE_CLOCK);
}
static void choose_setting(const SettingsRow *row){
 switch(row->action){
 case SETTING_OPEN:page_open(row->page);break;
 case SETTING_PREVIEW:preview_open(row->page);break;
 case SETTING_BRIGHTNESS:editor(SETTING_BRIGHTNESS,"Brightness",cfg.brightness,1,100,1);break;
 case SETTING_OFFSET:editor(SETTING_OFFSET,"UTC offset (minutes)",cfg.offset,-720,840,15);break;
 case SETTING_MENU_TIMEOUT:editor(SETTING_MENU_TIMEOUT,"Menu timeout (0 = Off)",cfg.menu_timeout,0,600,5);break;
 case SETTING_NOTICE_TIME:editor(SETTING_NOTICE_TIME,"Notification duration",cfg.notice_seconds,1,120,1);break;
 case SETTING_HOLD:cfg.hold_indicator=!cfg.hold_indicator;break;
 case SETTING_APPEARANCE:case SETTING_CONTRAST:case SETTING_CLOCK_FORMAT:{
  int value=row->action==SETTING_APPEARANCE?cfg.appearance:row->action==SETTING_CONTRAST?cfg.wallpaper_contrast:
   cfg.clock_format==12?1:cfg.clock_format==24?2:0;
  preview_style=row->action;preview_style_label=row->label;preview_parent=menu;
  page_open(PAGE_STYLE_PREVIEW);
  selected=value;
  break;
 }
 case SETTING_HOUR_ONLY:
  if(face_ready){
   Face next=face;next.hour_only=!next.hour_only;
   if(face_save(&next))face=next;
   else{info_text="Could not save clock face";page_open(PAGE_INFO);}
  }
  break;
 }
}
static void choose(void){
 Settings old=cfg;
 int count;
 const SettingsRow *rows=settings_rows(menu,&count);
 if(rows){if(selected>=0&&selected<count)choose_setting(&rows[selected]);}
 else switch(menu){
 case PAGE_APPS:page_open(app_entries[selected].page);break;
 case PAGE_CLOCK_TOOLS:{static const int pages[]={PAGE_TIMER,PAGE_WATCH,PAGE_ALARM,PAGE_APPS};page_open(pages[selected]);break;}
 case PAGE_QUICK:
  if(selected==0){int bedside=effective_profile()==2;editor(bedside,"Brightness",bedside?cfg.bedside_brightness:cfg.brightness,1,100,1);}
  else if(selected==1)cfg.muted=!cfg.muted;
  else if(selected==2){if(cfg.profile==2)set_profile(cfg.previous_profile);else if(effective_profile()==2)page_open(PAGE_QUIET);else set_profile(2);}
  else page_open(PAGE_SETTINGS);
  break;
 case PAGE_QUICK_MORE:
  if(selected==0)preview_open(PAGE_THEMES);
  else if(selected==1)page_open(PAGE_WEATHER);
  else if(selected==2)page_open(PAGE_AGENDA);
  else page_open(PAGE_SETTINGS);
  break;
 case PAGE_QUIET:
  if(selected==0)cfg.quiet_mode=cfg.quiet_mode?0:cfg.quiet_action;
  else if(!cfg.quiet_mode||selected==5)page_back();
  else if(selected==1)cfg.quiet_mode=cfg.quiet_action=3-cfg.quiet_mode;
  else if(selected==2||selected==3)editor(selected-1,selected==2?"Quiet start":"Quiet end",selected==2?cfg.quiet_start:cfg.quiet_end,0,1439,15);
  else editor(3,"Bedside brightness",cfg.bedside_brightness,1,100,1);
  break;
 case PAGE_WEATHER:if(selected==0)page_open(PAGE_WEATHER_HOURS);else if(selected==1)page_open(PAGE_WEATHER_DAYS);else page_back();break;
 case PAGE_AGENDA:page_back();break;
 case PAGE_WEATHER_HOURS:page_open(PAGE_WEATHER_DAYS);break;case PAGE_WEATHER_DAYS:page_open(PAGE_WEATHER_HOURS);break;
 case PAGE_TIMER:if(selected<3){static const int presets[]={300,900,1500};timer_end=mono()+presets[selected];alert=0;page_open(PAGE_CLOCK);}else if(selected==3)page_open(PAGE_TIMER_CUSTOM);else if(selected==4){timer_end=0;alert=0;}else page_back();break;
 case PAGE_TIMER_CUSTOM:if(selected<3)editor(selected,selected==0?"Hours":selected==1?"Minutes":"Seconds",custom_timer[selected],0,selected==0?23:59,1);else{int seconds=custom_timer[0]*3600+custom_timer[1]*60+custom_timer[2];if(seconds){timer_end=mono()+seconds;alert=0;page_open(PAGE_CLOCK);}}break;
 case PAGE_WATCH:if(selected==0)watch_toggle();else if(selected==1)watch_lap=watch_elapsed+(watch_start?mono()-watch_start:0);else if(selected==2){watch_elapsed=watch_start=watch_lap=0;}else page_back();break;
 case PAGE_ALARM:if(selected<2){cfg.alarm_hour=selected?8:7;cfg.alarm_minute=0;cfg.last_alarm_day=-1;page_open(PAGE_CLOCK);}else if(selected==2){custom_alarm[0]=cfg.alarm_hour>=0?cfg.alarm_hour:7;custom_alarm[1]=cfg.alarm_minute;page_open(PAGE_ALARM_CUSTOM);}else if(selected==3)cfg.alarm_hour=-1;else page_back();break;
 case PAGE_ALARM_CUSTOM:if(selected<2)editor(selected,selected?"Minutes":"Hour (24h)",custom_alarm[selected],0,selected?59:23,1);else{cfg.alarm_hour=custom_alarm[0];cfg.alarm_minute=custom_alarm[1];cfg.last_alarm_day=-1;page_open(PAGE_CLOCK);}break;
 case PAGE_HUB_WALLPAPER:case PAGE_HUB_AUDIO:
  if(hub_settings_ready()&&!hub_pending){
   int field=menu==PAGE_HUB_AUDIO?HUB_LYRICS+selected:selected;
   if(hub_options[field].hi==1)hub_settings_request(field,!hub_values[field]);
   else editor(field,hub_options[field].name,hub_values[field],hub_options[field].lo,hub_options[field].hi,hub_options[field].step);
  }
  break;
 case PAGE_DEVELOPER:{
  int phase=developer_usb_phase();
  if(selected==1||!developer_enabled()){page_back();break;}
  if(phase==USB_MENU_READY){
   if(mirror_frame||audio_pid>0)info_text="Stop screen and audio sharing first";
   else if(developer_usb_request("start"))break;
   else info_text="WinUSB preparation expired";
  }else if(phase==USB_MENU_STARTING||phase==USB_MENU_ACTIVE){
   if(developer_usb_request("stop"))break;
   info_text="USB Ethernet is returning";
  }else if(phase==USB_MENU_RESTORING)info_text="USB Ethernet is returning";
  else if(phase==USB_MENU_RECOVERY)info_text="Restart the TomTom to restore Ethernet";
  else{
   char kit[768];
   if(developer_usb_pid>0)break;
   if(!developer_usb_kit(kit,sizeof kit))info_text="Install the Developer USB kit first";
   else if(mirror_frame||audio_pid>0)info_text="Stop screen and audio sharing first";
   else if(developer_usb_launch())break;
   else info_text="Could not start WinUSB. Try again";
  }
  page_open(PAGE_INFO);
  break;
 }
 case PAGE_WALLPAPER:wallpaper_choose(selected);break;
 case PAGE_PRESETS:apply_device_preset(selected);old=cfg;break;
 case PAGE_STYLE_PREVIEW:apply_style_option();page_open(preview_parent);break;
 case PAGE_FACES:
  strcpy(cfg.face,face_names[selected]);
  if(!face_load()||save()){
   cfg=old;face_load();info_text="Could not keep face";page_open(PAGE_INFO);
  }else page_open(PAGE_CLOCK);
  old=cfg;break;
 case PAGE_THEMES:
  strcpy(cfg.theme_name,theme_names[selected]);
  if(!theme_load()||save()){
   cfg=old;theme_load();info_text="Could not keep theme";page_open(PAGE_INFO);
  }else page_open(PAGE_CLOCK);
  old=cfg;break;
 case PAGE_FEATURES:if(selected==0){cfg.telemetry=!cfg.telemetry;stats_at=0;}else if(selected==1){cfg.weather=(cfg.weather+1)%3;if(!cfg.weather){weather_at=0;weather_warning=weather_ahead=0;}}else if(selected==2){cfg.notifications=!cfg.notifications;notice_until=0;}else{cfg.media=!cfg.media;media_at=0;media_release_art();}break;
 case PAGE_MODES:set_profile(selected);page_open(PAGE_CLOCK);break;
 case PAGE_POWER:pending_power=selected+1;page_open(PAGE_CONFIRM);break;
 case PAGE_CONFIRM:
  if(selected==1)power_action(pending_power);
  else if(selected==2&&pending_power==3){pending_power=1;page_open(PAGE_CONFIRM);}
  else page_back();
  break;
 case PAGE_GPS:if(!gps_wanted)gps_open_page();break;
 case PAGE_MEDIA:page_open(PAGE_PLAYER);break;
 case PAGE_PLAYER:if(selected==0&&media_can_prev)media_send("previous",0);else if(selected==1&&media_can_play)media_send(media_playing?"pause":"play",0);else if(selected==2&&media_can_next)media_send("next",0);else if(selected==3){if(media_live()&&media_volume_ok)editor(0,"Windows volume",media_volume<0?50:media_volume,0,100,5);else{info_text="Volume unavailable on this player";page_open(PAGE_INFO);}}else if(selected==4)page_open(PAGE_MEDIA_MORE);break;
 case PAGE_MEDIA_MORE:if(selected==0){page_open(PAGE_LYRICS);lyrics_page=0;}else if(selected==1){info_text="Audio forwarding is set in host Settings";page_open(PAGE_INFO);}else page_back();break;
 case PAGE_EDIT:if(hub_settings_page(edit_parent))hub_settings_request(edit_field,edit_value);
 else if(edit_parent==PAGE_QUICK){if(edit_field)cfg.bedside_brightness=edit_value;else cfg.brightness=edit_value;}
 else if(edit_parent==PAGE_QUIET){
  if(edit_field==1&&edit_value!=cfg.quiet_end)cfg.quiet_start=edit_value;
  else if(edit_field==2&&edit_value!=cfg.quiet_start)cfg.quiet_end=edit_value;
  else if(edit_field==3)cfg.bedside_brightness=edit_value;
 }
 else if(edit_parent==PAGE_TIMER_CUSTOM)custom_timer[edit_field]=edit_value;
 else if(edit_parent==PAGE_ALARM_CUSTOM)custom_alarm[edit_field]=edit_value;
 else if(edit_parent==PAGE_PLAYER)media_send("volume",edit_value);
 else switch(edit_field){
 case SETTING_BRIGHTNESS:cfg.brightness=edit_value;break;
 case SETTING_OFFSET:cfg.offset=edit_value;break;
 case SETTING_MENU_TIMEOUT:cfg.menu_timeout=edit_value;break;
 case SETTING_NOTICE_TIME:cfg.notice_seconds=edit_value;break;
 }
 page_open(edit_parent);break;
 case PAGE_INFO:page_back();break;
 default:page_open(PAGE_APPS);break;}
 settings_commit(old);}
static void event(const char *kind){int before=selected;dirty=1;menu_activity=mono();
 if(mirror_busy()){
  if(!strcmp(kind,"power")||!strcmp(kind,"hold")||!strcmp(kind,"long")||!strcmp(kind,"back")||!strcmp(kind,"home"))mirror_release();
  return;
 }
 if(notice_live()&&notice_overlay_allowed()){notice_until=0;notice_release_art();return;}if(alert){alert=0;return;}if(!strcmp(kind,"home")){preview_cancel();page_open(PAGE_CLOCK);return;}if(!strcmp(kind,"hold")||!strcmp(kind,"long")||!strcmp(kind,"back")){page_back();return;}
 if(menu==PAGE_LYRICS&&lyrics_plain&&(!strcmp(kind,"tap")||!strcmp(kind,"double"))){lyrics_page+=!strcmp(kind,"tap")?1:-1;if(lyrics_page<0)lyrics_page=0;if(lyrics_page>600)lyrics_page=600;return;}
 if(menu==PAGE_EDIT&&(!strcmp(kind,"tap")||!strcmp(kind,"double"))){edit_value+=!strcmp(kind,"tap")?edit_step:-edit_step;if(edit_parent==PAGE_QUIET&&(edit_field==1||edit_field==2)){edit_value=(edit_value+1440)%1440;return;}if(edit_value>edit_max)edit_value=edit_min;if(edit_value<edit_min)edit_value=edit_max;return;}
 if(!strcmp(kind,"power")||!strcmp(kind,"double")){if(menu)choose();else page_open(PAGE_APPS);return;}
 if(!strcmp(kind,"tap")){if(menu){selected=(selected+1)%page_count();if(menu==PAGE_FACES||menu==PAGE_THEMES||menu==PAGE_PRESETS)preview_next();if(menu!=PAGE_PLAYER&&menu!=PAGE_EDIT){menu_anim_from=69+(before%4)*32;menu_anim_to=69+(selected%4)*32;menu_anim_start=(before/4==selected/4)?mono():0;}}else page_open(PAGE_QUICK);}}
static const char *setting_value(int action){
 switch(action){
 case SETTING_APPEARANCE:return cfg.appearance==0?"night":cfg.appearance==1?"day":"auto";
 case SETTING_HOLD:return cfg.hold_indicator?"on":"off";
 case SETTING_MENU_TIMEOUT:return cfg.menu_timeout?NULL:"off";
 case SETTING_CLOCK_FORMAT:return cfg.clock_format==12?"12 hour":cfg.clock_format==24?"24 hour":"face default";
 case SETTING_CONTRAST:return cfg.wallpaper_contrast?"on":"off";
 case SETTING_HOUR_ONLY:return !face_ready?"unavailable":face.hour_only?"on":"off";
 default:return NULL;
 }
}
static void page_label(int i,char *s,size_t cap,int *symbol){
 const char *v="Back";
 int count;
 const SettingsRow *rows=settings_rows(menu,&count);
 if(rows){
  const SettingsRow *row=&rows[i];
  const char *value=setting_value(row->action);
  *symbol=row->symbol;
  if(value)snprintf(s,cap,"%s / %s",row->label,value);
  else snprintf(s,cap,"%s",row->label);
  return;
 }
 *symbol=ICON_BACK;switch(menu){
 case PAGE_APPS:v=app_entries[i].label;*symbol=app_entries[i].symbol;break;
 case PAGE_CLOCK_TOOLS:{static const char *labels[]={"Timer","Stopwatch","Alarm","Back"};static const int icons[]={ICON_HOURGLASS,5,8,ICON_BACK};v=labels[i];*symbol=icons[i];break;}
 case PAGE_QUICK:
  if(i==0){v="Brightness";*symbol=6;}
  else if(i==1){v=cfg.muted?"Muted":notifications_muted()?"Quiet hours":"Mute";*symbol=ICON_BELL;}
  else if(i==2){v=effective_profile()==2?"Bedside on":"Bedside";*symbol=2;}
  else{v="Settings";*symbol=12;}
  break;
 case PAGE_QUICK_MORE:{static const char *labels[]={"Theme","Weather","Agenda","Settings"};static const int icons[]={ICON_PALETTE,ICON_FORECAST,ICON_CALENDAR,12};v=labels[i];*symbol=icons[i];break;}
 case PAGE_QUIET:
  if(i==0){*symbol=ICON_CALENDAR;snprintf(s,cap,"Schedule / %s",cfg.quiet_mode?"on":"off");return;}
  if(!cfg.quiet_mode||i==5)break;
  if(i==1){*symbol=cfg.quiet_mode==1?ICON_BELL:2;snprintf(s,cap,"Behavior / %s",cfg.quiet_mode==1?"mute":"bedside");return;}
  if(i==2||i==3){int minute=i==2?cfg.quiet_start:cfg.quiet_end;*symbol=0;snprintf(s,cap,"%s / %02d:%02d",i==2?"Start":"End",minute/60,minute%60);return;}
  *symbol=6;snprintf(s,cap,"Bedside brightness / %d",cfg.bedside_brightness);return;
 case PAGE_TIMER:{static const char *labels[]={"5 minutes","15 minutes","25 minutes","Custom duration","Cancel timer","Back"};static const int icons[]={ICON_HOURGLASS,ICON_HOURGLASS,ICON_HOURGLASS,ICON_SLIDERS,ICON_CANCEL,ICON_BACK};v=labels[i];*symbol=icons[i];break;}
 case PAGE_TIMER_CUSTOM:if(i<3){snprintf(s,cap,"%s   %02d",i==0?"Hours":i==1?"Minutes":"Seconds",custom_timer[i]);*symbol=ICON_HOURGLASS;return;}v="Start timer";*symbol=ICON_START;break;
 case PAGE_WATCH:v=i==0?(watch_start?"Pause":watch_elapsed?"Resume":"Start"):i==1?"Record lap":i==2?"Reset":"Back";*symbol=i==0?(watch_start?ICON_PAUSE:ICON_START):i==1?ICON_FLAG:i==2?ICON_RESTART:ICON_BACK;break;
 case PAGE_ALARM:{static const char *labels[]={"07:00 daily","08:00 daily","Custom time","Disable alarm","Back"};static const int icons[]={8,8,ICON_SLIDERS,ICON_CANCEL,ICON_BACK};v=labels[i];*symbol=icons[i];break;}
 case PAGE_ALARM_CUSTOM:if(i<2){snprintf(s,cap,"%s   %02d",i?"Minutes":"Hour",custom_alarm[i]);*symbol=8;return;}v="Save daily alarm";*symbol=ICON_CHECK;break;
 case PAGE_HUB_WALLPAPER:case PAGE_HUB_AUDIO:{
  int field=menu==PAGE_HUB_AUDIO?HUB_LYRICS+i:i;
  int value=hub_pending&&hub_pending_field==field?hub_pending_value:hub_values[field];
  *symbol=field==HUB_CHIME?ICON_BELL:field==HUB_LYRICS?ICON_CAPTIONS:ICON_SLIDERS;
  if(!hub_settings_ready())snprintf(s,cap,"%s",hub_options[field].name);
  else if(hub_options[field].hi==1)snprintf(s,cap,"%s / %s",hub_options[field].name,value?"on":"off");
  else snprintf(s,cap,"%s / %d%%",hub_options[field].name,value);
  return;
 }
 case PAGE_DEVELOPER:
  if(i==0){
   int phase=developer_usb_phase();
   *symbol=ICON_USB;
   char kit[768];
   v=phase==USB_MENU_READY?"Start WinUSB":phase==USB_MENU_ACTIVE||phase==USB_MENU_STARTING?"Return to Ethernet":phase==USB_MENU_RESTORING?"Check restore status":phase==USB_MENU_RECOVERY?"Recovery instructions":developer_usb_pid>0||developer_usb_kit(kit,sizeof kit)?"Switch to WinUSB":"WinUSB setup";
  }
  break;
 case PAGE_WALLPAPER:*symbol=2;v=i==0?"PC wallpaper":i<=3?wallpaper_presets[i-1]:wallpaper_options[i-4].name;break;
 case PAGE_PRESETS:v=clock_presets[i].label;*symbol=0;break;
 case PAGE_FEATURES:snprintf(s,cap,"%s / %s",i==0?"Telemetry":i==1?"Weather":i==2?"Notifications":"Media",i==1?(cfg.weather==0?"off":cfg.weather==1?"unusual":"always"):(i==0?cfg.telemetry:i==2?cfg.notifications:cfg.media)?"on":"off");*symbol=i==0?1:i==1?ICON_FORECAST:i==2?ICON_BELL:11;return;
 case PAGE_MODES:{static const char *labels[]={"Minimal","Desk","Bedside"};v=labels[i];*symbol=i;break;}
 case PAGE_POWER:v=i==0?"Suspend":i==1?"Restart":"Shut down";*symbol=i==0?2:i==1?ICON_RESTART:13;break;
 case PAGE_CONFIRM:v=i==0?"Cancel":i==2?"Suspend instead":pending_power==1?"Suspend now":pending_power==2?"Restart now":"Shut down now";*symbol=i==0?ICON_CANCEL:i==2||pending_power==1?2:pending_power==2?ICON_RESTART:13;break;
 case PAGE_MEDIA:v="Spotify";*symbol=SYM_SPOTIFY;break;
 case PAGE_MEDIA_MORE:v=i==0?"Lyrics / subtitles":i==1?"Audio output":"Back";*symbol=i==0?ICON_CAPTIONS:i==1?ICON_SPEAKER:ICON_BACK;break;
 default:break;}snprintf(s,cap,"%s",v);}
static void weather_draw(void){char s[80],label[32],value[40];int i,start=(selected/4)*4;struct tm clock;uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent();text(16,7,menu==PAGE_WEATHER_HOURS?"Hourly":menu==PAGE_WEATHER_DAYS?"7 days":"Weather",3,fg);localtime_now(&clock);clock_label(s,sizeof s,&clock);text(W-14-measured(s),13,s,1,muted);forecast_age(s,sizeof s);text_fit(16,43,s,288,1,muted);
 if(menu_backdrop_active())glass_rounded(8,65,W-16,148,12,menu_backdrop_panel(rgb(10,14,24)),160);
 if(menu==PAGE_WEATHER){if(forecast||weather_live()){int temp=weather_live()?weather_temp:forecast->hour[0].temp,code=weather_live()?weather_code:forecast->hour[0].code;weather_icon(30,83,code,accent,theme_color(theme.background));snprintf(s,sizeof s,"%d C",temp/10);text(73,73,s,4,fg);text_fit(24,126,weather_label(code),274,1,muted);
 if(weather_live()&&weather_warning){
  snprintf(s,sizeof s,"%s: %s",weather_ahead?"Next 6 hours":"Now",weather_warning_label());
  text_fit(24,151,s,272,1,accent);
 }}else{text_lines(18,85,"Enable weather in app settings. Stored forecasts appear here after a hub refresh.",284,3,1,muted);}
 {const char *items[]={"Hourly","7 days","Back"};for(i=0;i<3;i++){rounded(12+i*102,183,94,31,11,i==selected?menu_selection():theme_color(theme.background));text_fit(22+i*102,189,items[i],76,1,i==selected?fg:muted);}}center(221,"Tap: browse / power: select",1,muted);return;}
 if(!forecast){text_lines(18,95,"No stored forecast. Connect the hub with weather enabled.",284,3,1,muted);return;}
 for(i=start;i<start+4&&i<page_count();i++){int y=72+(i-start)*32,code,rain,temp,low=0;if(i==selected)rounded(9,y-3,302,31,10,menu_selection());if(menu==PAGE_WEATHER_HOURS){ForecastHour *h=&forecast->hour[i];forecast_time(label,sizeof label,h->when,"%H:%M");code=h->code;rain=h->rain;temp=h->temp;}else{ForecastDay *d=&forecast->day[i];forecast_time(label,sizeof label,d->when,"%a %d");code=d->code;rain=d->rain;temp=d->high;low=d->low;}
 text(19,y,label,1,fg);weather_icon(105,y-1,code,accent,theme_color(theme.background));if(menu==PAGE_WEATHER_DAYS)snprintf(value,sizeof value,"%d / %d C",low/10,temp/10);else snprintf(value,sizeof value,"%d C",temp/10);text_fit(142,y,value,101,1,fg);if(rain>=0){snprintf(value,sizeof value,"%d%%",rain);text(262,y,value,1,muted);}}
 snprintf(s,sizeof s,"%d/%d  Tap next / power %s",selected+1,page_count(),menu==PAGE_WEATHER_HOURS?"week":"hourly");center(221,s,1,muted);}
static void agenda_draw(void){
 int i,start=(selected/4)*4;char time_label[12],clock_s[16];struct tm clock;
 uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent(),surface=menu_selection();
 text(16,7,"Agenda",3,fg);localtime_now(&clock);clock_label(clock_s,sizeof clock_s,&clock);text(W-14-measured(clock_s),13,clock_s,1,muted);text_fit(16,39,"Times use host local timezone",288,1,muted);
 if(menu_backdrop_active())glass_rounded(8,62,W-16,152,12,menu_backdrop_panel(rgb(10,14,24)),160);
 if(!agenda_count){text_lines(20,94,"Agenda is off or no upcoming events were found. Configure an HTTPS ICS feed in host Settings.",280,3,1,muted);center(221,"Tap: browse / power: back",1,muted);return;}
 for(i=start;i<start+4&&i<agenda_count;i++){
  int y=68+(i-start)*37;
  if(i==selected)rounded(10,y-3,300,34,9,surface);
  snprintf(time_label,sizeof time_label,"%s",agenda_time[i]);
  text_fit(19,y,agenda_title[i],276-measured(time_label),1,i==selected?fg:muted);
  text(W-16-measured(time_label),y,time_label,1,accent);
  if(agenda_location[i][0])text_fit(20,y+15,agenda_location[i],280,1,muted);
 }
 center(221,"Tap: next event / power: back",1,muted);
}
static void menu_tile(int x,int y,int width,int height,int focused){
 uint16_t panel=menu_backdrop_panel(rgb(12,17,28)),active=menu_selection();
 if(menu_backdrop_active())
  glass_rounded(x,y,width,height,10,focused?active:panel,focused?222:180);
 else rounded(x,y,width,height,10,focused?active:theme_color(theme.surface));
 if(focused)rounded(x+5,y+7,3,height-14,1,menu_accent());
}

static void apps_draw(void){
 uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent();
 char label[32];
 for(int i=0;i<page_count();i++){
  int x=10+(i%2)*152,y=43+(i/2)*43,width=i==page_count()-1?300:148,symbol;
  menu_tile(x,y,width,38,i==selected);
  page_label(i,label,sizeof label,&symbol);
  icon(x+14,y+7,symbol,i==selected?accent:muted,i==selected?menu_selection():theme_color(theme.surface));
  text_fit(x+46,y+10,label,width-58,2,i==selected?fg:muted);
 }
 center(221,"Tap next / Power open / Hold back",1,muted);
}

static void quick_settings_draw(void){
 uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent(),bg=theme_color(theme.background),battery;
 int bedside=effective_profile()==2;
 char level[24];
 const char *titles[]={"Brightness","Alerts","Bedside","Settings"};
 const char *values[]={level, cfg.muted?"Muted":notifications_muted()?"Quiet hours":"On",bedside?"On":"Off","Device"};
 const int symbols[]={6,ICON_BELL,2,12};
 if(bedside)snprintf(level,sizeof level,"%d%%  bedside",cfg.bedside_brightness);
 else if(cfg.dynamic_brightness&&horizon_enabled())snprintf(level,sizeof level,"Auto %d%%",cfg.brightness);
 else snprintf(level,sizeof level,"%d%%",cfg.brightness);
 battery_refresh();
 battery=battery_state==1||battery_state==2?accent:muted;
 icon(244,7,14,battery,bg);
 if(battery_state==2){stroke(254,9,250,14,fg);stroke(250,14,255,14,fg);stroke(255,14,252,19,fg);}
 rounded(282,14,16,9,5,link_live()?accent:muted);
 rounded(284,16,12,5,3,bg);
 rounded(292,8,16,9,5,link_live()?accent:muted);
 rounded(294,10,12,5,3,bg);
 if(link_live())stroke(291,17,299,13,accent);else rect(288,13,8,5,bg);
 for(int i=0;i<4;i++){
  int x=12+(i%2)*150,y=55+(i/2)*73;
  menu_tile(x,y,144,64,i==selected);
  icon(x+13,y+19,symbols[i],i==selected?accent:muted,i==selected?menu_selection():theme_color(theme.surface));
  text_fit(x+43,y+11,titles[i],94,2,fg);
  text_fit(x+43,y+40,values[i],94,1,i==selected?accent:muted);
 }
 center(221,"Tap next / Power select / Hold back",1,muted);
}

static int brightness_editor_open(void){
 return edit_parent==PAGE_QUICK ||
  (edit_parent==PAGE_SETTINGS_DISPLAY&&edit_field==SETTING_BRIGHTNESS) ||
  (edit_parent==PAGE_QUIET&&edit_field==3);
}

static void brightness_editor_draw(void){
 uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent();
 uint16_t panel=menu_backdrop_panel(rgb(12,17,28)),track=theme_color(theme.surface);
 int bedside=(edit_parent==PAGE_QUICK&&edit_field)||(edit_parent==PAGE_QUIET&&edit_field==3);
 char percent[16];
 if(menu_backdrop_active())glass_rounded(12,48,296,132,13,panel,215);
 else rounded(12,48,296,132,13,track);
 snprintf(percent,sizeof percent,"%d%%",edit_value);
 center(60,percent,4,fg);
 center(112,bedside?"Bedside level":cfg.dynamic_brightness&&horizon_enabled()?"Automatic brightness limit":"Display brightness",1,muted);
 for(int i=0;i<10;i++){
  int width=(edit_value-i*10)*24/10,x=19+i*29;
  if(width>24)width=24;
  rounded(x,142,24,13,4,horizon_mix(panel,fg,7));
  if(width>0)rounded(x,142,width,13,width>6?3:1,accent);
 }
 text(21,161,"Dimmer",1,muted);
 text(W-21-measured("Brighter"),161,"Brighter",1,muted);
 center(191,"Tap + / Double tap -",1,fg);
 center(218,"Power save / Hold cancel",1,muted);
}

static void wallpaper_gallery_draw(void){
 const uint16_t *thumb=NULL;
 char label[96],counter[24];
 int x,y,symbol;
 uint16_t bg=theme_color(theme.background),fg=theme_color(theme.foreground),muted=theme_color(theme.muted);
 const char *status=wallpaper_request[0]?"Waiting for hub...":wallpaper_result[0]?wallpaper_result:
  !wallpaper_options_ready?"Loading previews...":NULL;
 rect(0,0,W,H,bg);
 page_label(selected,label,sizeof label,&symbol);
 snprintf(counter,sizeof counter,"%d/%d",selected+1,page_count());
 text_fit(14,7,label,236,1,fg);
 text(W-14-measured(counter),7,counter,1,muted);
 rounded(38,22,244,184,8,theme_color(theme.surface));
 if(wallpaper_gallery&&(wallpaper_gallery_mask&(1u<<selected)))
  thumb=wallpaper_gallery+(size_t)selected*WALLPAPER_THUMB_W*WALLPAPER_THUMB_H;
 if(thumb){
  for(y=0;y<180;y++)for(x=0;x<240;x++)
   pixels[(y+24)*W+x+40]=thumb[(y/3)*WALLPAPER_THUMB_W+x/3];
 }else center(105,wallpaper_options_ready?"Preview unavailable":"Waiting for hub",1,muted);
 if(status)text_fit(12,207,status,296,1,fg);
 center(223,"Tap next / Power apply / Hold back",1,muted);
}
static void navigation_draw(void){char s[96],a[24],b[24];int i,start=(selected/4)*4;uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted),accent=menu_accent(),bg=theme_color(theme.background),active=menu_selection();double now=mono();
 if(menu==PAGE_FACES||menu==PAGE_THEMES||menu==PAGE_PRESETS||menu==PAGE_STYLE_PREVIEW){
  struct tm t;
  int preview_page=menu;
  Settings saved=cfg;
  Face active_face=face;
  Theme active_theme=theme;
  unsigned char *active_pixels=face_pixels;
  int active_ready=face_ready;
  const char *label=menu==PAGE_FACES?face_names[selected]:menu==PAGE_THEMES?theme_names[selected]:
   menu==PAGE_PRESETS?clock_presets[selected].label:
   preview_style==SETTING_APPEARANCE?(selected==0?"Night":selected==1?"Day":"Auto"):
   preview_style==SETTING_CLOCK_FORMAT?(selected==0?"Face default":selected==1?"12 hour":"24 hour"):
   selected?"On":"Off";
  if((menu==PAGE_FACES||menu==PAGE_PRESETS)&&preview_face_ready){
   strcpy(cfg.face,menu==PAGE_FACES?face_names[selected]:clock_presets[selected].face);
   face=preview_face_model;
   if(preview_face_pixels)face_pixels=preview_face_pixels;
   face_ready=1;
  }
  if((menu==PAGE_THEMES||menu==PAGE_PRESETS)&&preview_theme_ready)theme=preview_theme_model;
  if(menu==PAGE_STYLE_PREVIEW)apply_style_option();
  localtime_now(&t);appearance_apply(t.tm_hour);
  menu=PAGE_CLOCK;
  if(horizon_enabled()){
   time_t epoch;
   unsigned int phase=horizon_clock(&t,&epoch);
   horizon_draw(&t,phase,epoch);
  }
  else if(face_ready)face_draw_height(&t,193);
  else wallpaper_bg(theme_color(theme.background));
  menu=preview_page;
  rounded(8,194,304,46,10,theme_color(theme.surface));
  if(menu==PAGE_STYLE_PREVIEW)snprintf(s,sizeof s,"%s / %s",preview_style_label,label);
  else snprintf(s,sizeof s,"%s  %d/%d",label,selected+1,page_count());
  center(196,s,1,theme_color(theme.foreground));
  center(218,"Tap next / Power keep / Hold back",1,theme_color(theme.muted));
  cfg=saved;face=active_face;theme=active_theme;face_pixels=active_pixels;face_ready=active_ready;appearance_apply(t.tm_hour);
  return;
 }
 if(menu==PAGE_GPS){gps_draw();return;}
 if(menu==PAGE_WALLPAPER){wallpaper_gallery_draw();return;}
 if(weather_page(menu)){weather_draw();return;}
 if(menu==PAGE_AGENDA){agenda_draw();return;}
 if(menu==PAGE_LYRICS){lyrics_draw();return;}
 if(menu==PAGE_PLAYER){media_draw();return;}text_fit(18,8,page_title(),220,3,fg);
 if(menu!=PAGE_QUICK&&menu!=PAGE_QUICK_MORE){struct tm clock;char clock_s[16];localtime_now(&clock);clock_label(clock_s,sizeof clock_s,&clock);text(W-14-measured(clock_s),13,clock_s,1,muted);}
 if(menu==PAGE_APPS){apps_draw();return;}
 if(menu==PAGE_EDIT&&brightness_editor_open()){brightness_editor_draw();return;}
 if(menu==PAGE_EDIT){if(edit_parent==PAGE_QUIET&&(edit_field==1||edit_field==2))snprintf(s,sizeof s,"%02d:%02d",edit_value/60,edit_value%60);else snprintf(s,sizeof s,"%d",edit_value);center(85,s,5,accent);center(160,"Tap + / double tap -",1,muted);center(191,"Power: apply / hold 1.5s: cancel",1,muted);return;}
 if(menu==PAGE_INFO){
  rounded(8,66,304,124,12,menu_backdrop_panel(rgb(10,14,24)));
  text_fit(16,90,info_text,288,1,fg);
  center(160,"Power to go back",1,fg);
  return;
 }
 if(menu==PAGE_QUICK){quick_settings_draw();return;}
 else if(menu==PAGE_WATCH){duration_text(a,sizeof a,(int)(watch_elapsed+(watch_start?now-watch_start:0)));duration_text(b,sizeof b,(int)watch_lap);snprintf(s,sizeof s,"%s   /   Lap %s",a,b);text(20,43,s,1,accent);}
 else if(menu==PAGE_CONFIRM)text_fit(20,43,pending_power==1?"Alarms cannot wake the device":
  pending_power==3?"Unplug USB before shutting down":"Clock will stop until restarted",280,1,muted);
 else if(menu==PAGE_ALARM)text(20,43,"Daily / silent visual alerts",1,muted);
 else if(menu==PAGE_DEVELOPER){
  int phase=developer_usb_phase();
  const char *message=phase==USB_MENU_READY?"WinUSB ready to start":
   phase==USB_MENU_ACTIVE?"WinUSB active":
   phase==USB_MENU_RESTORING?"Restoring the Ethernet connection":
   phase==USB_MENU_RECOVERY?"Ethernet recovery needs a restart":
   phase==USB_MENU_STARTING?"Switching from USB Ethernet":
   developer_usb_pid>0?"Starting WinUSB":
   developer_usb_failed?"Could not start / USB Ethernet":"USB Ethernet";
  text_fit(20,43,message,280,1,fg);
 }
 else if(menu==PAGE_MEDIA)text(20,43,"Controls your connected Spotify player",1,muted);
 else if(hub_settings_page(menu)){
  const char *message=hub_pending?"Saving to hub...":!hub_settings_ready()?"Connect the hub to edit":hub_result==1?"Saved on hub":hub_result==2?"Could not save":"";
  text_fit(20,43,message,280,1,muted);
 }
 else if(page_count()>4){snprintf(s,sizeof s,"%d / %d",selected+1,page_count());text(255,43,s,1,muted);}
 if(menu_backdrop_active())glass_rounded(8,63,W-16,138,12,menu_backdrop_panel(rgb(10,14,24)),150);
 {double progress=menu_anim_start?(now-menu_anim_start)/0.18:1;int y;if(progress>1)progress=1;if(progress<0)progress=0;progress=1-(1-progress)*(1-progress);y=menu_anim_start?(int)(menu_anim_from+(menu_anim_to-menu_anim_from)*progress):69+(selected%4)*32;if(menu_backdrop_active())glass_rounded(12,y,296,30,11,active,210);else rounded(12,y,296,30,11,active);}
 for(i=start;i<start+4&&i<page_count();i++){int y=73+(i-start)*32,symbol;uint16_t surface=i==selected?active:(menu_backdrop_active()?menu_backdrop_panel(rgb(10,14,24)):bg);page_label(i,s,sizeof s,&symbol);if(symbol==SYM_SPOTIFY)spotify_mark(23,y-2,23);else icon(23,y-2,symbol,accent,surface);text_fit(57,y-2,s,238,2,i==selected?fg:muted);}
 if(menu==PAGE_SETTINGS||menu==PAGE_DEVELOPER||(menu>=PAGE_SETTINGS_CLOCK&&menu<=PAGE_SETTINGS_SYSTEM))
  center(221,"Tap next / Power select / Hold back",1,muted);
 else center(221,"Tap: browse / power: select",1,muted);}
