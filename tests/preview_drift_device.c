/* Renders the home screen with the real device code, then dumps exactly what the
 * device would export to the PC preview (model + assets) plus its own pixels.
 * usage: preview_drift_device ASSETS_DIR OUT_PREFIX [WALLPAPER_RGB565] [FACE] [studio] */
#define main fracture_program_main
#include "../device/src/fracture.c"
#undef main
#include <assert.h>
static void dump(const char *prefix,const char *suffix,const void *data,size_t size){char path[512];FILE *f;snprintf(path,sizeof path,"%s.%s",prefix,suffix);f=fopen(path,"wb");assert(f);if(size)assert(fwrite(data,1,size,f)==size);fclose(f);}
static void check_celestial_motion(void){
 const int rise=6*3600, set=18*3600, night=set+45*60;
 HorizonDay day={rise+30*60,rise,rise+45*60,set,night};
 HorizonBody early=horizon_body(day);
 day.seconds=(rise+set)/2;
 HorizonBody midday=horizon_body(day);
 day.seconds=set-30*60;
 HorizonBody late=horizon_body(day);
 assert(!early.moon && !midday.moon && !late.moon);
 assert(midday.y<early.y && midday.y<late.y);
 assert(early.x<midday.x && midday.x<late.x);
 day.seconds=set+60;
 assert(horizon_body(day).opacity==0);
 day.seconds=86399;
 HorizonBody before=horizon_body(day);
 day.seconds=0;
 HorizonBody after=horizon_body(day);
 assert(before.moon && after.moon && after.opacity==32);
 assert(abs(before.x-after.x)<=1 && abs(before.y-after.y)<=1);
 day.seconds=rise;
 assert(horizon_body(day).opacity==0);
}
int main(int argc,char **argv){
 char root[]="/tmp/fracture-drift-XXXXXX",path[512],settings[512],reply[4096],model[8192];
 assert(argc>=3&&mkdtemp(root));
 snprintf(settings,sizeof settings,"%s/settings.cfg",root);config_path=settings;assets_path=argv[1];
 load();theme_load();
 snprintf(model,sizeof model,"face %s",argc>4?argv[4]:"aqua");command(model,reply,sizeof reply);assert(!strcmp(reply,"OK\n")&&face_ready);
 {char blink[]="face-set blink 0";command(blink,reply,sizeof reply);}
 ui_font_load();
 if(argc>3&&argv[3][0]){char buf[W*H*2];FILE *f=fopen(argv[3],"rb");FILE *o;assert(f&&fread(buf,1,sizeof buf,f)==sizeof buf);fclose(f);
  snprintf(path,sizeof path,"%s/wallpaper.rgb",root);
  o=fopen(path,"wb");assert(o&&fwrite(buf,1,sizeof buf,o)==sizeof buf);fclose(o);wallpaper_load();assert(wallpaper);unlink(path);}
 wall_override=1767268800; /* fixed instant: 2026-01-01 12:00:00 UTC */
 int settings_sample=argc>5&&!strcmp(argv[5],"settings");
 int notice_sample=argc>5&&!strcmp(argv[5],"notice");
 int cloudy_sample=argc>5&&!strcmp(argv[5],"cloudy");
 int solar_sample=argc>5&&!strcmp(argv[5],"solar");
 int moon_sample=argc>5&&!strcmp(argv[5],"moon");
 if(settings_sample){selected=1;}
 else if(argc>5&&!notice_sample&&!cloudy_sample&&!solar_sample&&!moon_sample){
  snprintf(path,sizeof path,"%s/faces",root);
  assert(!mkdir(path,0700));
  snprintf(model,sizeof model,"face-layout %s 84,26,2,1|8,65,62,120|78,65,62,120|176,65,62,120|246,65,62,120|1,4,199,88,20|5,100,199,92,20|7,200,199,114,20",cfg.face);
  command(model,reply,sizeof reply);assert(!strcmp(reply,"OK\n"));
  face_path(path,sizeof path,1);unlink(path);
  snprintf(path,sizeof path,"%s/faces",root);assert(!rmdir(path));
  wall_override+=34*60;
 }
 if(notice_sample){
  char push[]="notice-push 8,0,0000000000000029 43616c656e646172,44657369676e20726576696577,5468652064657369676e207265766965772073746172747320696e2074656e206d696e757465732e";
  command(push,reply,sizeof reply);
  assert(!strcmp(reply,"OK\n")&&notice_live()&&notice_span==8);
  /* Check the fully visible card immediately after receipt. */
  notice_until-=0.02;
  if(wallpaper){
   notice_art=malloc(4608);
   assert(notice_art);
   for(int i=0;i<48*48;i++)notice_art[i]=i%48<24?0xfc08:0x079f;
  }
 }
 if(!strcmp(cfg.face,"horizon")){
  check_celestial_motion();
  /* Also exercise night-time weather and the now-playing footer over an
   * existing wallpaper. Scene changes must replace the exported asset. */
  cfg.offset=0;
  if(wallpaper){
   const time_t noon=wall_override;
   const int hours[]={5,8,17,20};
   const int scenes[]={HORIZON_NIGHT,HORIZON_DAWN,HORIZON_DAY,HORIZON_SUNSET,HORIZON_NIGHT};
   unsigned long hashes[4]={0};
   for(int i=0;i<4;i++){
    wall_override=noon+(hours[i]-12)*3600-1;
    render();
    assert(horizon_loaded==scenes[i] && horizon_image && horizon_hash);
    hashes[i]=horizon_hash;
    for(int j=0;j<i;j++)assert(hashes[j]!=hashes[i]);
    wall_override++;
    render();
    assert(horizon_loaded==scenes[i+1] && horizon_image && horizon_hash!=hashes[i]);
   }
   assert(horizon_hash==hashes[0]);
   assert(horizon_departing&&horizon_departing_scene==HORIZON_SUNSET);
   wall_override+=HORIZON_FADE_SECONDS;
   render();
   assert(!horizon_departing);
   cfg.weather=2;weather_code=63;weather_temp=246;weather_at=mono();
   render();
   assert(horizon_loaded_look==HORIZON_WET&&horizon_hash!=hashes[0]);
   assert(horizon_departing&&horizon_weather_fade_until>mono());
   assert(memcmp(horizon_departing+200*W,horizon_image+200*W,(H-200)*W*2));
   horizon_weather_fade_until=mono()-1;
   render();
   assert(!horizon_departing);
   cfg.media=1;media_at=media_clock_at=mono();media_duration=200;media_position_ms=75000;
   strcpy(media_title,"Midnight City");strcpy(media_artist,"M83");
   {
    uint16_t first[W*H];
    render();
    memcpy(first,pixels,sizeof first);
    wall_override_usec=250000;
    render();
    /* The rain moves, while the time, date and Now Playing stay legible. */
    assert(memcmp(first,pixels,sizeof first));
    wall_override_usec=0;
   }
  }
  if(cloudy_sample){
   unsigned long clear_hash;
   weather_at=0;
   render();
   if(horizon_weather_fade_until){
    horizon_weather_fade_until=mono()-1;
    render();
   }
   clear_hash=horizon_hash;
   cfg.weather=2;
   weather_code=3;
   weather_at=mono();
   render();
   assert(horizon_loaded_look==HORIZON_CLOUDY&&horizon_hash!=clear_hash);
   assert(horizon_departing&&horizon_weather_fade_until>mono());
   assert(!memcmp(horizon_departing+200*W,horizon_image+200*W,(H-200)*W*2));
   horizon_weather_fade_until=mono()-1;
  }
  if(solar_sample){
   wall_override=1767268800;
   weather_at=0;
   horizon_solar[0]=(HorizonSolarDay){1767225600,1767243900,wall_override-600};
   horizon_solar_count=1;
  }
  if(moon_sample){
   weather_at=0;
   horizon_solar[0]=(HorizonSolarDay){1767225600,1767249000,1767286800};
   horizon_solar_count=1;
   wall_override=1767306600; /* Clear night at 22:30 UTC. */
   horizon_release();
  }
  if(settings_sample){
   cfg.appearance=wallpaper?1:0;
   cfg.weather=2;
   weather_code=51;
   weather_at=mono();
   horizon_release();
  }
 }
 if(settings_sample) menu=PAGE_SETTINGS;
 if(notice_sample){
  double expiry=notice_until;
  int top_border=(H-92)*W+W/2;
  uint16_t background;
  notice_until=0;
  render();
  background=pixels[top_border];
  notice_until=expiry;
  render();
  assert(pixels[top_border]!=background);
 }else render();
 home_model(model,sizeof model);
 if(settings_sample){
  char *end=strstr(model,"\nEND\n");
  assert(end&&end-model+32<sizeof model);
  strcpy(end,"\npreview_settings=1\nEND\n");
 }
 dump(argv[2],"model",model,strlen(model));
 dump(argv[2],"dev565",pixels,sizeof pixels);
 dump(argv[2],"atlas",face_pixels,170000);
 dump(argv[2],"font",ui_font,ui_font?45699:0);
 if(notice_sample) dump(argv[2],"notice",notice_art,notice_art?4608:0);
 unsigned long image_hash;
 uint16_t *image=home_wallpaper(&image_hash);
 if(!strcmp(cfg.face,"horizon")){
  assert(image && image!=wallpaper && image_hash);
  assert(horizon_loaded==(solar_sample?HORIZON_SUNSET:(wallpaper||moon_sample)?HORIZON_NIGHT:HORIZON_DAY));
  if(settings_sample) assert(horizon_menu_active&&horizon_loaded_look==HORIZON_WET);
 }
 dump(argv[2],"wallpaper",image,image?sizeof pixels:0);
 unlink(config_path);rmdir(root);return 0;}
