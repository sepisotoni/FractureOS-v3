/* Optional cards use sources the active clock already owns. */
#ifndef FRACTURE_RENDER_ONLY
static void gps_widget_label(int kind,char *value,size_t size);
#endif
static void face_widgets_draw(int height){
 int i;
 if(effective_profile()==2)return;
 for(i=0;i<FACE_WIDGET_COUNT;i++){
  FaceWidget w=face.widgets[i];
  char value[48];
  int y,h;
  if(!w.kind)continue;
  y=w.y*height/H;h=w.h*height/H;
  if(h<12)continue;
  switch(w.kind){
  case 1:
   battery_refresh();
   snprintf(value,sizeof value,"%s",battery_state==2?"Charging":battery_state==1?"On battery":"Battery --");
   break;
  case 2:snprintf(value,sizeof value,"Hub %s",link_live()?"connected":"offline");break;
  case 3:
   if(weather_live())snprintf(value,sizeof value,"Weather %.1f C",weather_temp/10.0);
   else snprintf(value,sizeof value,"Weather --");
   break;
  case 4:
   if(timer_end>mono()){
    char time[16];duration_text(time,sizeof time,(int)(timer_end-mono()+0.999));
    snprintf(value,sizeof value,"Timer %s",time);
   }else snprintf(value,sizeof value,"Timer idle");
   break;
  case 6:case 7:
#ifndef FRACTURE_RENDER_ONLY
   gps_widget_label(w.kind,value,sizeof value);
#else
   snprintf(value,sizeof value,"Open GPS");
#endif
   break;
  default:{
   time_t now=wall_override?wall_override:time(NULL);
   struct tm *utc=gmtime(&now);
   if(utc&&utc->tm_year>=120)strftime(value,sizeof value,"UTC %H:%M",utc);
   else snprintf(value,sizeof value,"UTC --:--");
   break;
  }}
  rounded(w.x,y,w.w,h,5,theme_color(theme.surface));
  text_fit(w.x+4,y+(h-ui_height(1))/2,value,w.w-8,1,theme_color(theme.foreground));
 }
}
