#define main fracture_program_main
#include "../device/src/fracture.c"
#undef main
#include <assert.h>

static void select_item(const char *label){
 int count=page_count(),symbol;
 size_t length=strlen(label);
 char actual[80];
 while(count--){
  page_label(selected,actual,sizeof actual,&symbol);
  if(!strncmp(actual,label,length)&&(!actual[length]||!strncmp(actual+length," / ",3))){
   event("power");
   return;
  }
  event("tap");
 }
 assert(!"Missing menu item");
}

static void test_horizon_brightness(void){
 const time_t midnight=1797811200;
 const int hours[]={0,5,8,17,20};
 const int levels[]={18,65,100,55,18};
 Settings before=cfg;
 Face before_face=face;
 time_t before_clock=wall_override;
 int before_ready=face_ready;
 char enable[]="dynamic-brightness 1",disable[]="dynamic-brightness 0",reply[32];

 cfg.offset=0;
 cfg.profile=1;
 cfg.quiet_mode=0;
 cfg.brightness=100;
 strcpy(cfg.face,"horizon");
 face_ready=1;
 face.layout=face.studio_layout=0;
 command(enable,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n"));
 cfg.dynamic_brightness=0;
 load();
 assert(cfg.dynamic_brightness);
 for(int i=0;i<5;i++){
  wall_override=midnight+hours[i]*3600+HORIZON_FADE_SECONDS;
  assert(brightness_target()==levels[i]);
 }
 wall_override=midnight+17*3600+2;
 assert(brightness_target()==78);
 cfg.brightness=50;
 assert(brightness_target()==39);
 cfg.brightness=1;
 assert(brightness_target()==1);
 cfg.quiet_mode=2;
 cfg.quiet_start=16*60;
 cfg.quiet_end=18*60;
 assert(brightness_target()==cfg.bedside_brightness);
 cfg.quiet_mode=0;
 cfg.brightness=100;
 command(disable,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&brightness_target()==100);
 {
  const long rise=midnight+5*3600+17*60+23,set=midnight+18*3600+46*60+13;
  const long events[]={rise,rise+45*60,set,set+45*60};
  const int modes[]={HORIZON_NIGHT,HORIZON_DAWN,HORIZON_DAY,HORIZON_SUNSET,HORIZON_NIGHT};
  struct tm clock;
  time_t epoch;
  unsigned int phase;
  horizon_solar[0]=(HorizonSolarDay){midnight,rise,set};
  horizon_solar_count=1;
  assert(horizon_solar_valid(horizon_solar[0]));
  cfg.offset=120;
  for(int i=0;i<4;i++){
   HorizonTiming timing;
   wall_override=events[i]-1;
   phase=horizon_clock(&clock,&epoch);
   assert(horizon_timing(epoch,phase).scene==modes[i]);
   wall_override++;
   phase=horizon_clock(&clock,&epoch);
   timing=horizon_timing(epoch,phase);
   assert(timing.scene==modes[i+1]&&timing.previous==modes[i]&&timing.step==0);
   wall_override+=2;
   phase=horizon_clock(&clock,&epoch);
   assert(horizon_timing(epoch,phase).step==2*HORIZON_FPS);
  }
  assert(!horizon_solar_at(midnight+86400));
  horizon_solar_count=0;
 }
 cfg=before;
 face=before_face;
 face_ready=before_ready;
 wall_override=before_clock;
 assert(!save());
}

static void test_settings_groups(void){
 Settings before=cfg;
 char label[40];
 int i,symbol;
 static const char *groups[]={"Clock","Display","Apps & alerts","System"};
 static const char *apps[]={"Home","Clock","Agenda","Media","Weather","GPS","Settings"};

 page_open(PAGE_APPS);
 assert(page_count()==7);
 for(i=0;i<7;i++){
  page_label(i,label,sizeof label,&symbol);
  assert(!strcmp(label,apps[i]));
 }
 page_open(PAGE_QUICK);
 assert(page_count()==4);
 for(i=0;i<4;i++){
  page_label(i,label,sizeof label,&symbol);
  if(i==0)assert(!strcmp(label,"Brightness"));
  if(i==1)assert(!strcmp(label,"Mute")||!strcmp(label,"Muted")||!strcmp(label,"Quiet hours"));
  if(i==2)assert(!strcmp(label,"Bedside")||!strcmp(label,"Bedside on"));
  if(i==3)assert(!strcmp(label,"Settings"));
 }
 page_open(PAGE_APPS);
 select_item("Settings");
 assert(menu==PAGE_SETTINGS&&page_count()==4);
 for(i=0;i<4;i++){
  page_label(i,label,sizeof label,&symbol);
  assert(!strcmp(label,groups[i]));
 }
 select_item("Clock");
 select_item("Time zone");
 assert(menu==PAGE_EDIT&&edit_value==before.offset);
 event("tap");event("power");
 assert(menu==PAGE_SETTINGS_CLOCK&&cfg.offset==before.offset+15);
 select_item("Clock format");
 assert(menu==PAGE_STYLE_PREVIEW&&cfg.clock_format==before.clock_format);
 event("tap");render();
 assert(cfg.clock_format==before.clock_format);
 event("power");
 assert(menu==PAGE_SETTINGS_CLOCK&&cfg.clock_format==12);
 {
  int hour_only=face.hour_only;
  select_item("Hour only at :00");
  assert(face.hour_only!=hour_only);
  select_item("Hour only at :00");
  assert(face.hour_only==hour_only);
 }
 select_item("Clock mode");
 assert(menu==PAGE_MODES);
 event("hold");
 assert(menu==PAGE_SETTINGS_CLOCK);
 select_item("Faces");
 for(i=0;i<page_count()&&(!preview_face_ready||!strcmp(face_names[selected],before.face));i++)event("tap");
 assert(preview_face_ready&&strcmp(face_names[selected],before.face)&&!strcmp(cfg.face,before.face));
 render();
 event("hold");
 assert(menu==PAGE_SETTINGS_CLOCK&&!preview_face_pixels&&!strcmp(cfg.face,before.face));
 select_item("Quick presets");
 event("tap");render();
 assert(menu==PAGE_PRESETS&&preview_face_ready&&preview_theme_ready&&!strcmp(cfg.face,before.face));
 event("hold");
 event("hold");

 select_item("Display");
 select_item("Brightness");
 assert(menu==PAGE_EDIT&&edit_value==before.brightness);
 event("tap");event("hold");
 assert(menu==PAGE_SETTINGS_DISPLAY&&cfg.brightness==before.brightness);
 select_item("Brightness");
 event("tap");event("power");
 assert(menu==PAGE_SETTINGS_DISPLAY&&cfg.brightness==before.brightness+1);
 select_item("Themes");
 event("tap");
 assert(preview_theme_ready&&strcmp(theme_names[selected],before.theme_name)&&!strcmp(cfg.theme_name,before.theme_name));
 event("hold");
 assert(menu==PAGE_SETTINGS_DISPLAY&&!strcmp(cfg.theme_name,before.theme_name));
 select_item("Appearance");
 assert(menu==PAGE_STYLE_PREVIEW&&cfg.appearance==before.appearance);
 event("tap");event("power");
 assert(cfg.appearance==(before.appearance+1)%3);
 select_item("Wallpaper contrast");
 event("tap");event("power");
 assert(cfg.wallpaper_contrast!=before.wallpaper_contrast);
 event("hold");

 select_item("Apps & alerts");
 select_item("Quiet hours");
 assert(!cfg.quiet_mode&&page_count()==2);
 select_item("Schedule");
 select_item("Start");
 assert(menu==PAGE_EDIT&&edit_value==before.quiet_start);
 event("hold");event("hold");
 assert(menu==PAGE_SETTINGS_ALERTS);
 select_item("Notification time");
 event("tap");event("power");
 assert(menu==PAGE_SETTINGS_ALERTS&&cfg.notice_seconds==before.notice_seconds+1);
 select_item("Features");
 assert(menu==PAGE_FEATURES);
 event("hold");event("hold");

 select_item("System");
 select_item("Menu timeout");
 event("tap");event("power");
 assert(menu==PAGE_SETTINGS_SYSTEM&&cfg.menu_timeout==before.menu_timeout+5);
 select_item("Hold indicator");
 assert(cfg.hold_indicator!=before.hold_indicator);
 select_item("Power");
 assert(menu==PAGE_POWER);
 select_item("Shut down");
 assert(menu==PAGE_CONFIRM&&selected==0&&page_count()==3);
 select_item("Suspend instead");
 assert(menu==PAGE_CONFIRM&&pending_power==1&&selected==0&&page_count()==2);
 select_item("Cancel");
 assert(menu==PAGE_POWER);
 select_item("Shut down");
 select_item("Shut down now");
 assert(menu==PAGE_INFO&&strstr(info_text,"unavailable"));
 event("power");
 assert(menu==PAGE_CONFIRM&&selected==0);
 select_item("Cancel");
 event("hold");event("hold");event("hold");
 assert(menu==PAGE_APPS&&selected==6);

 event("home");event("tap");
 select_item("Settings");
 select_item("Display");
 event("hold");event("hold");
 assert(menu==PAGE_QUICK&&selected==3);
 event("home");
 cfg=before;
 assert(!save());
}

static void test_shutdown_guard(void){
 unsigned int regs[0x58/4]={0};
 int old_gpio=gpio;
 const volatile unsigned int *old_regs=power_regs;
 power_regs=regs;
 gpio=42;
 regs[0x50/4]=0x5560;
 regs[0x54/4]=0xf9;
 assert(strstr(shutdown_blocked(),"Unplug USB"));
 regs[0x54/4]=0xfa;
 assert(strstr(shutdown_blocked(),"Release Power"));
 regs[0x54/4]=0xfb;
 assert(!shutdown_blocked());
 regs[0x50/4]|=4;
 assert(shutdown_blocked());
 regs[0x50/4]=0x5568;
 assert(!shutdown_blocked());
 gpio=-1;
 assert(shutdown_blocked());
 gpio=old_gpio;
 power_regs=old_regs;
}

static void test_wallpaper_picker(void){
 char line[128],reply[2048],label[40];
 FILE *gallery_file=tmpfile();
 uint16_t pixel=0xf81f;
 int i;
 int symbol;
 assert(gallery_file);
 page_open(PAGE_SETTINGS);
 select_item("Display");
 select_item("Wallpaper");
 assert(menu==PAGE_WALLPAPER&&page_count()==4);
 strcpy(line,"status");command(line,reply,sizeof reply);
 assert(strstr(reply,"\"wallpaper_picker\":true"));
 strcpy(line,"wallpaper-options abcd,not-hex");command(line,reply,sizeof reply);
 assert(!strncmp(reply,"ERR",3)&&page_count()==4);
 strcpy(line,"wallpaper-options abcdef0123456789,4c616b65");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&page_count()==5);
 assert(fputc(31,gallery_file)==31&&fputc(0,gallery_file)==0);
 for(i=0;i<5*WALLPAPER_THUMB_W*WALLPAPER_THUMB_H;i++)assert(fwrite(&pixel,sizeof pixel,1,gallery_file)==1);
 rewind(gallery_file);
 strcpy(line,"abcdef0123456789,4c616b65");
 assert(wallpaper_read_options(line,gallery_file)&&wallpaper_gallery&&wallpaper_gallery_mask==31);
 fclose(gallery_file);
 page_label(4,label,sizeof label,&symbol);
 assert(!strcmp(label,"Lake"));
 selected=4;
 wallpaper_gallery_draw();
 assert(pixels[24*W+40]==pixel&&!wallpaper_request[0]);
 event("power");
 strcpy(line,"status");command(line,reply,sizeof reply);
 assert(strstr(reply,"\"wallpaper_request\":\"abcdef0123456789\""));
 strcpy(line,"wallpaper-result 2 4f4b");command(line,reply,sizeof reply);
 assert(!strncmp(reply,"ERR",3)&&wallpaper_request[0]);
 strcpy(line,"wallpaper-result 1 4f4b");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&!wallpaper_request[0]&&!strcmp(wallpaper_result,"OK"));
 event("back");
 assert(menu==PAGE_SETTINGS_DISPLAY&&selected==0&&!wallpaper_gallery);
 event("home");
}

static void test_lyrics_reentry(void){
 char line[128],reply[128];
 page_open(PAGE_LYRICS);
 strcpy(line,"media-state 0,0,10,30,1,1,1,1");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n"));
 snprintf(line,sizeof line,"lyrics-begin 2,%lu",media_identity());command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n"));
 strcpy(line,"lyrics-line 500 4f6e65");command(line,reply,sizeof reply);
 strcpy(line,"lyrics-line 1500 54776f");command(line,reply,sizeof reply);
 strcpy(line,"lyrics-commit");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&lyrics_index==-1);
 strcpy(line,"media-clock 1500,0");command(line,reply,sizeof reply);
 assert(lyrics_sync()&&lyrics_index==1&&!strcmp(lyrics_line[1],"Two"));
 strcpy(line,"media-clock 500,0");command(line,reply,sizeof reply);
 assert(lyrics_sync()&&lyrics_index==0&&!strcmp(lyrics_line[1],"One"));
 event("back");
 assert(!lyrics_window);
 {
  unsigned int generation=lyrics_generation;
  page_open(PAGE_LYRICS);
  assert(lyrics_generation==generation+1&&!lyrics_line[1][0]&&!lyrics_plain);
 }
 event("home");
 strcpy(line,"media-clear");command(line,reply,sizeof reply);
}

static void test_mirror_raw_listener(void){
 char line[128],reply[128];
 struct sockaddr_in address;
 socklen_t length=sizeof address;
 strcpy(line,"mirror-start 0123456789abcdef0123456789abcdef raw-rgb332");
 command(line,reply,sizeof reply);
 assert(!strcmp(reply,"18747\n")&&mirror_listener>=0&&mirror_ack&&mirror_compact);
 assert(!getsockname(mirror_listener,(struct sockaddr*)&address,&length));
 assert(ntohs(address.sin_port)==18747&&ntohl(address.sin_addr.s_addr)==INADDR_LOOPBACK);
 mirror_release();
 strcpy(line,"mirror-start 0123456789abcdef0123456789abcdef raw");
 command(line,reply,sizeof reply);
 assert(!strcmp(reply,"18747\n")&&mirror_listener>=0&&!mirror_ack&&!mirror_compact);
 mirror_release();
}

static void test_audio_peer_routing(void){
 assert(audio_peer_allowed(0x7f000001U,1));
 assert(!audio_peer_allowed(0xc0a86501U,1));
 assert(audio_peer_allowed(0xc0a86501U,0));
 assert(!audio_peer_allowed(0x7f000001U,0));
}

static void test_audio_receive_timeout(void){
 int mode;
 for(mode=0;mode<=1;mode++){
  int pair[2],status;pid_t child;unsigned char value=0;struct timeval timeout=audio_receive_timeout(mode);
  assert(socketpair(AF_UNIX,SOCK_STREAM,0,pair)==0);
  assert(setsockopt(pair[0],SOL_SOCKET,SO_RCVTIMEO,&timeout,sizeof timeout)==0);
  child=fork();assert(child>=0);
  if(child==0){close(pair[0]);usleep(700000);(void)send(pair[1],"X",1,MSG_NOSIGNAL);close(pair[1]);_exit(0);}
  close(pair[1]);
  if(mode)assert(audio_read_all(pair[0],&value,1)&&value=='X');
  else assert(!audio_read_all(pair[0],&value,1));
  close(pair[0]);assert(waitpid(child,&status,0)==child&&WIFEXITED(status));
 }
}

static void test_mirror_receiver(void){
 const unsigned char secret[]="0123456789abcdef0123456789abcdef";
 unsigned char first[6]={'F','R','M','1',1,44},delta[6]={'F','R','M','1',0,1},reply[4];
 unsigned char *records=calloc(MIRROR_TILES,MIRROR_RECORD_BYTES);
 int peer[2],i;
 assert(records&&socketpair(AF_UNIX,SOCK_STREAM,0,peer)==0&&mirror_nonblock(peer[1]));
 page_open(PAGE_APPS);
 assert(page_count()==7&&!mirror_frame);
 event("home");
 mirror_peer=peer[1];mirror_deadline=mono()+6;
 mirror_ack=1;
 memcpy(mirror_secret,secret,sizeof mirror_secret);
 assert(audio_write_all(peer[0],secret,sizeof mirror_secret));
 mirror_step(mono());
 assert(mirror_authenticated&&audio_read_all(peer[0],reply,sizeof reply)&&!memcmp(reply,"OKAY",4));
 for(i=0;i<MIRROR_TILES;i++){
  records[i*MIRROR_RECORD_BYTES]=(unsigned char)(i>>8);
  records[i*MIRROR_RECORD_BYTES+1]=(unsigned char)i;
 }
 records[2]=0x00;records[3]=0xf8;
 assert(audio_write_all(peer[0],first,sizeof first)&&audio_write_all(peer[0],records,100));
 mirror_step(mono());
 assert(!mirror_frame);
 assert(audio_write_all(peer[0],records+100,(size_t)MIRROR_TILES*MIRROR_RECORD_BYTES-100));
 for(i=0;i<4&&!mirror_frame;i++)mirror_step(mono());
 assert(mirror_frame&&mirror_frame[0]==0xf800);
 assert(menu==PAGE_CLOCK&&mirror_pending_ack);
 mirror_presented();
 assert(audio_read_all(peer[0],reply,1)&&reply[0]=='F');
 memset(records,0,MIRROR_RECORD_BYTES);records[1]=21;records[2]=0x1f;
 assert(audio_write_all(peer[0],delta,sizeof delta)&&audio_write_all(peer[0],records,MIRROR_RECORD_BYTES));
 mirror_step(mono());
 mirror_draw();
 assert(pixels[0]==0xf800&&pixels[16*W+16]==0x001f);
 mirror_presented();
 assert(audio_read_all(peer[0],reply,1)&&reply[0]=='F');
 close(peer[0]);
 mirror_step(mono());
 assert(!mirror_frame&&!mirror_records&&mirror_peer<0);
 event("power");
 assert(menu==PAGE_APPS&&!mirror_busy());
 event("home");
 assert(socketpair(AF_UNIX,SOCK_STREAM,0,peer)==0);
 mirror_peer=peer[1];
 event("power");
 assert(menu==PAGE_CLOCK&&!mirror_busy());
 close(peer[0]);
 mirror_release();
 free(records);
}

static void test_mirror_rgb332_receiver(void){
 const unsigned char secret[]="0123456789abcdef0123456789abcdef";
 unsigned char first[6]={'F','R','M','2',1,44},reply[4];
 unsigned char *records=calloc(MIRROR_TILES,MIRROR_RGB332_RECORD_BYTES);
 int peer[2],i;
 assert(records&&socketpair(AF_UNIX,SOCK_STREAM,0,peer)==0&&mirror_nonblock(peer[1]));
 page_open(PAGE_APPS);event("home");
 mirror_peer=peer[1];mirror_deadline=mono()+6;
 mirror_ack=1;
 memcpy(mirror_secret,secret,sizeof mirror_secret);
 assert(audio_write_all(peer[0],secret,sizeof mirror_secret));
 mirror_step(mono());
 assert(mirror_authenticated&&audio_read_all(peer[0],reply,sizeof reply)&&!memcmp(reply,"OKAY",4));
 mirror_compact=1;
 for(i=0;i<MIRROR_TILES;i++){
  records[i*MIRROR_RGB332_RECORD_BYTES]=(unsigned char)(i>>8);
  records[i*MIRROR_RGB332_RECORD_BYTES+1]=(unsigned char)i;
 }
 records[2]=0xe0;
 assert(audio_write_all(peer[0],first,sizeof first)&&audio_write_all(peer[0],records,(size_t)MIRROR_TILES*MIRROR_RGB332_RECORD_BYTES));
 for(i=0;i<4&&!mirror_frame;i++)mirror_step(mono());
 assert(mirror_frame&&mirror_frame[0]==0xf800);
 mirror_draw();
 assert(pixels[0]==0xf800&&mirror_pending_ack);
 mirror_presented();
 assert(audio_read_all(peer[0],reply,1)&&reply[0]=='F');
 close(peer[0]);
 mirror_step(mono());
 assert(!mirror_frame&&!mirror_records&&mirror_peer<0);
 free(records);
}

static void test_face_studio(void){
 const char *layout="12,10,2,1|8,52,62,120|78,52,62,120|176,52,62,120|246,52,62,120|1,4,198,86,20|6,94,198,100,20|7,202,198,114,20";
 char line[512],reply[4096],path[640];
 Face original=face;
 snprintf(line,sizeof line,"face-layout different-face %s",layout);
 command(line,reply,sizeof reply);
 assert(strstr(reply,"ERR active face changed")&&!memcmp(&face,&original,sizeof face));
 snprintf(line,sizeof line,"face-layout %s %s|0",cfg.face,layout);
 command(line,reply,sizeof reply);
 assert(!strncmp(reply,"ERR",3)&&!memcmp(&face,&original,sizeof face));
 snprintf(line,sizeof line,"face-layout %s %s",cfg.face,layout);
 command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&face_load()&&face.studio_layout&&face.date_scale==2);
 assert(face.digit[3][0]==246&&face.widgets[0].kind==1&&face.widgets[1].kind==6&&face.widgets[2].kind==7);
 strcpy(line,"face-get");command(line,reply,sizeof reply);
 assert(strstr(reply,"\"face_id\":")&&strstr(reply,"\"widget2\":\"7,202,198,114,20\""));
 home_model(reply,sizeof reply);
 assert(strstr(reply,"\nstudio_layout=1.000\n")&&strstr(reply,"\nwidget1=6,94,198,100,20\n"));
 face_path(path,sizeof path,1);
 assert(!unlink(path)&&face_load());
}

static void test_gps_fix(void){
 const char *body="GNRMC,102430.00,A,3345.000,S,01825.000,E,0,0,151126";
 const char *void_fix="GPRMC,102431.00,V,,,,,,,151126";
 const char *bad_fix="$GPRMC,102432.00,V,,,,,,,151126*00\n";
 char sentence[128],label[48],model[8192];
 unsigned int checksum=0;
 double now=mono();
 size_t i;
 page_open(PAGE_APPS);select_item("GPS");
 assert(menu==PAGE_GPS&&gps_wanted&&gps_fd<0);
 for(i=0;body[i];i++)checksum^=(unsigned char)body[i];
 snprintf(sentence,sizeof sentence,"$%s*%02X\r\n",body,checksum);
 gps_feed(sentence,13,now);
 assert(!gps_fix.at);
 gps_feed(sentence+13,strlen(sentence)-13,now);
 assert(gps_valid&&gps_fix.utc==102430&&gps_fix.at==now);
 assert(gps_fix.latitude==-33.75&&gps_fix.longitude>18.416&&gps_fix.longitude<18.417);
 gps_feed(sentence,strlen(sentence),now+15);
 assert(gps_fix.at==now);
 gps_feed(bad_fix,strlen(bad_fix),now);
 assert(gps_valid);
 checksum=0;
 for(i=0;void_fix[i];i++)checksum^=(unsigned char)void_fix[i];
 snprintf(sentence,sizeof sentence,"$%s*%02X\n",void_fix,checksum);
 gps_feed(sentence,strlen(sentence),now);
 assert(!gps_valid&&gps_fix.at==now);
 home_model(model,sizeof model);
 assert(!strstr(model,"-33.75")&&!strstr(model,"102430"));
 event("back");
 assert(menu==PAGE_APPS&&!gps_wanted);
 gps_widget_label(6,label,sizeof label);
 assert(!strcmp(label,"-33.75,18.42"));
 gps_step(now+301);
 gps_widget_label(7,label,sizeof label);
 assert(!strcmp(label,"Open GPS")&&!gps_fix.at);
 event("home");
}

static void test_hub_settings(void){
 char line[160],reply[4096];
 unsigned int seq;
 page_open(PAGE_SETTINGS);select_item("Display");select_item("Wallpaper style");
 assert(menu==PAGE_HUB_WALLPAPER&&!hub_settings_ready());
 select_item("Day brightness");
 assert(menu==PAGE_HUB_WALLPAPER&&!hub_pending);
 strcpy(line,"hub-settings 68,50,0,45,1,0,0,0");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&hub_settings_ready());
 select_item("Day brightness");
 assert(menu==PAGE_EDIT&&edit_value==68);
 event("tap");event("power");
 seq=hub_pending;
 assert(menu==PAGE_HUB_WALLPAPER&&seq&&hub_pending_field==HUB_DIM&&hub_pending_value==73&&hub_values[HUB_DIM]==68);
 strcpy(line,"status");command(line,reply,sizeof reply);
 assert(strstr(reply,"\"hub_settings_view\":true")&&strstr(reply,"\"hub_settings_value\":73"));
 snprintf(line,sizeof line,"hub-settings 73,50,0,45,1,0,%u,1",seq);
 command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&!hub_pending&&hub_result==1&&hub_values[HUB_DIM]==73);
 event("back");event("back");select_item("Apps & alerts");select_item("Hub settings");
 assert(menu==PAGE_HUB_AUDIO);
 select_item("Notification chime");
 assert(hub_pending&&hub_pending_field==HUB_CHIME&&hub_pending_value==1);
 hub_settings_tick(mono()+16);
 assert(!hub_pending&&!hub_settings_ready()&&hub_result==2);
 event("home");
}

static void test_quiet_and_notification_icons(void){
 char line[256],reply[4096],pending[]="/tmp/fracture-icon-test-XXXXXX";
 const char *original_art_path=notice_art_path;
 uint16_t art[2304]={0xabcd};
 Settings old=cfg;
 int fd=mkstemp(pending),i;
 assert(fd>=0&&write(fd,art,sizeof art)==sizeof art&&!close(fd));
 notice_art_path=pending;
 strcpy(line,"quiet-hours 2,1310,410,9");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&cfg.quiet_action==2);
 strcpy(line,"quiet-hours 0,1310,410,9,2");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&!cfg.quiet_mode&&cfg.quiet_action==2);
 cfg.quiet_action=1;load();assert(cfg.quiet_action==2&&cfg.quiet_start==1310&&cfg.quiet_end==410&&cfg.bedside_brightness==9);
 page_open(PAGE_QUIET);assert(page_count()==2);
 select_item("Schedule");assert(cfg.quiet_mode==2&&page_count()==6);
 cfg=old;cfg.profile=0;cfg.notifications=1;cfg.muted=cfg.quiet_mode=0;
 strcpy(line,"notice-push 10,0,0123456789abcdef,0000000000000001 417070,5469746c65,426f6479");
 command(line,reply,sizeof reply);assert(!strcmp(reply,"OK art-miss\n")&&!notice_art);
 strcpy(line,"notice-art store 0123456789abcdef,0000000000000001");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&notice_art&&notice_art[0]==art[0]);
 for(i=2;i<=5;i++){
  snprintf(line,sizeof line,"notice-art store 1111111111111111,%016x",i);
  command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n")&&notice_art[0]==art[0]);
 }
 strcpy(line,"notice-push 10,0,1111111111111111,0000000000000001 417070,5469746c65,426f6479");
 command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n")&&notice_art&&notice_art[0]==art[0]);
 strcpy(line,"notice-art store 0123456789abcdef,0000000000000006");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&notice_icon_find("0000000000000002")<0&&notice_icon_find("0000000000000001")>=0);
 strcpy(line,"feature notifications 0");command(line,reply,sizeof reply);
 assert(!strcmp(reply,"OK\n")&&!notice_art&&notice_icon_find("0000000000000001")<0);
 notice_art_path=original_art_path;
 assert(!unlink(pending));
 cfg=old;assert(save()==0);event("home");
}

int main(void){static const char *preset_faces[]={"blue-outline","sunset","aqua","neon"},*preset_themes[]={"blue","amber","teal","midnight"},*preset_atlases[]={"digit-atlas.pgm","digit-atlas-solid.pgm","digit-atlas-nunito.pgm"};static const int preset_layouts[]={1,1,2,2};char root[]="/tmp/fracture-core-test-XXXXXX",path[256],face_dir[256],assets_dir[256],theme_dir[256],asset_path[256],source[512],cwd[256],line[128],reply[2048];int i;assert(mkdtemp(root));assert(getcwd(cwd,sizeof cwd));snprintf(path,sizeof path,"%s/settings.cfg",root);snprintf(face_dir,sizeof face_dir,"%s/faces",root);snprintf(assets_dir,sizeof assets_dir,"%s/assets",root);snprintf(theme_dir,sizeof theme_dir,"%s/themes",root);assert(!mkdir(face_dir,0700));assert(!mkdir(assets_dir,0700));assert(!mkdir(theme_dir,0700));for(i=0;i<4;i++){snprintf(source,sizeof source,"%s/assets/faces/%s.face",cwd,preset_faces[i]);snprintf(asset_path,sizeof asset_path,"%s/%s.face",assets_dir,preset_faces[i]);assert(!symlink(source,asset_path));snprintf(source,sizeof source,"%s/assets/themes/%s.theme",cwd,preset_themes[i]);snprintf(asset_path,sizeof asset_path,"%s/%s.theme",theme_dir,preset_themes[i]);assert(!symlink(source,asset_path));}for(i=0;i<3;i++){snprintf(source,sizeof source,"%s/assets/faces/%s",cwd,preset_atlases[i]);snprintf(asset_path,sizeof asset_path,"%s/%s",assets_dir,preset_atlases[i]);assert(!symlink(source,asset_path));}config_path=path;assets_path=assets_dir;
 assert(!strcmp(weather_label(0),"Clear"));assert(!strcmp(weather_label(1),"Mostly clear"));assert(!strcmp(weather_label(2),"Partly cloudy"));assert(!strcmp(weather_label(3),"Overcast"));assert(!strcmp(weather_label(57),"Heavy freezing drizzle"));assert(!strcmp(weather_label(96),"Thunderstorm with hail"));assert(!strcmp(weather_label(98),"Unknown"));
 strcpy(line,"profile bedside");command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));assert(cfg.profile==2);
 strcpy(line,"brightness 101");command(line,reply,sizeof reply);assert(!strncmp(reply,"ERR",3));assert(cfg.brightness==30);
 strcpy(line,"offset -720");command(line,reply,sizeof reply);assert(cfg.offset==-720);
 cfg.offset=0;load();assert(cfg.offset==-720);
 strcpy(line,"timer 3");command(line,reply,sizeof reply);assert(timer_end>mono());
 strcpy(line,"timer 0");command(line,reply,sizeof reply);assert(timer_end==0);
 strcpy(line,"event power");command(line,reply,sizeof reply);assert(menu==1);
 strcpy(line,"event tap");command(line,reply,sizeof reply);assert(selected==1);
 strcpy(line,"event power");command(line,reply,sizeof reply);assert(menu==PAGE_CLOCK_TOOLS);
 strcpy(line,"event long");command(line,reply,sizeof reply);assert(menu==PAGE_APPS);
 strcpy(line,"event home");command(line,reply,sizeof reply);assert(menu==0);
 strcpy(line,"ui-timeout menu 3");command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));
 page_open(PAGE_APPS);menu_activity=10;menu_timeout_tick(12);assert(menu==PAGE_APPS);
 touch_down=1;menu_timeout_tick(13);assert(menu==PAGE_APPS);
 touch_held=1;menu_timeout_tick(13);assert(menu==PAGE_CLOCK);touch_down=touch_held=0;
 page_open(PAGE_LYRICS);menu_activity=10;menu_timeout_tick(20);assert(menu==PAGE_LYRICS);
 strcpy(line,"ui-timeout menu 0");command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));
 page_open(PAGE_APPS);menu_activity=10;menu_timeout_tick(20);assert(menu==PAGE_APPS);
 menu=PAGE_APPS;selected=2;strcpy(line,"event power");command(line,reply,sizeof reply);assert(menu==PAGE_AGENDA);
 strcpy(line,"agenda-item 0,31343a3330,4d656574696e67,4f6666696365");command(line,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));assert(agenda_count==1&&!strcmp(agenda_title[0],"Meeting")&&!strcmp(agenda_time[0],"14:30")&&!strcmp(agenda_location[0],"Office"));
 strcpy(line,"status");command(line,reply,sizeof reply);assert(strstr(reply,"\"agenda_view\":true"));
 strcpy(line,"event power");command(line,reply,sizeof reply);assert(menu==PAGE_APPS);
 strcpy(line,"agenda-clear");command(line,reply,sizeof reply);assert(agenda_count==0);
 page_open(PAGE_SETTINGS);select_item("Clock");select_item("Quick presets");assert(menu==PAGE_PRESETS&&page_count()==4);
 for(i=0;i<4;i++){menu=PAGE_PRESETS;selected=i;strcpy(line,"event power");command(line,reply,sizeof reply);assert(menu==PAGE_CLOCK&&!strcmp(cfg.face,preset_faces[i])&&!strcmp(cfg.theme_name,preset_themes[i])&&face.layout==preset_layouts[i]);}
 strcpy(line,"alarm 25 0");command(line,reply,sizeof reply);assert(!strncmp(reply,"ERR",3));assert(cfg.alarm_hour==-1);
 strcpy(line,"alarm 7 30");command(line,reply,sizeof reply);assert(cfg.alarm_hour==7&&cfg.alarm_minute==30);
 strcpy(line,"alarm off");command(line,reply,sizeof reply);assert(cfg.alarm_hour==-1);
 test_settings_groups();
 test_horizon_brightness();
 test_shutdown_guard();
 test_wallpaper_picker();
 test_lyrics_reentry();
 test_audio_peer_routing();
 test_audio_receive_timeout();
 test_mirror_raw_listener();
 test_mirror_receiver();
 test_mirror_rgb332_receiver();
 test_face_studio();
 test_gps_fix();
 test_hub_settings();
 test_quiet_and_notification_icons();
 render();for(i=0;i<4;i++){snprintf(asset_path,sizeof asset_path,"%s/%s.face",assets_dir,preset_faces[i]);unlink(asset_path);snprintf(asset_path,sizeof asset_path,"%s/%s.face",face_dir,preset_faces[i]);unlink(asset_path);snprintf(asset_path,sizeof asset_path,"%s/%s.theme",theme_dir,preset_themes[i]);unlink(asset_path);}for(i=0;i<3;i++){snprintf(asset_path,sizeof asset_path,"%s/%s",assets_dir,preset_atlases[i]);unlink(asset_path);}assert(!rmdir(theme_dir));assert(!rmdir(assets_dir));unlink(path);assert(!rmdir(face_dir));assert(!rmdir(root));puts("PASS core settings, bounds, four presets, menu, timers, alarm and renderer");return 0;}
