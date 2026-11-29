/* Hub settings are a live snapshot. The hub owns the persistent preferences. */
enum {HUB_DIM,HUB_BLUR,HUB_NIGHT_AUTO,HUB_NIGHT_DIM,HUB_LYRICS,HUB_CHIME,HUB_SETTING_COUNT};
static const struct {const char *name;int lo,hi,step;} hub_options[HUB_SETTING_COUNT]={
 {"Day brightness",20,120,5},{"Menu blur",0,100,5},{"Dim at night",0,1,1},
 {"Night brightness",20,100,5},{"Lyrics lookup",0,1,1},{"Notification chime",0,1,1}
};
static int hub_values[HUB_SETTING_COUNT],hub_pending_field,hub_pending_value,hub_result;
static unsigned int hub_seq,hub_pending;
static double hub_state_at,hub_requested_at;

static int hub_settings_ready(void){return hub_state_at&&mono()-hub_state_at<12;}
static void hub_settings_request(int field,int value){
 if(hub_pending)return;
 if(!hub_settings_ready()){hub_result=2;return;}
 if(value==hub_values[field])return;
 if(!++hub_seq)hub_seq=1;
 hub_pending=hub_seq;hub_pending_field=field;hub_pending_value=value;
 hub_requested_at=mono();hub_result=0;
}
static void hub_settings_tick(double now){
 if(hub_pending&&now-hub_requested_at>=15){hub_pending=0;hub_result=2;dirty=1;}
 if(hub_state_at&&now-hub_state_at>=12){hub_state_at=0;dirty=1;}
}
static int hub_settings_state(const char *data){
 int values[HUB_SETTING_COUNT],result,i;
 unsigned int ack;
 char tail;
 if(sscanf(data,"%d,%d,%d,%d,%d,%d,%u,%d%c",&values[0],&values[1],&values[2],&values[3],&values[4],&values[5],&ack,&result,&tail)!=8||
    result<0||result>2)return 0;
 for(i=0;i<HUB_SETTING_COUNT;i++)
  if(values[i]<hub_options[i].lo||values[i]>hub_options[i].hi)return 0;
 if(!hub_settings_ready()||memcmp(hub_values,values,sizeof hub_values))dirty=1;
 memcpy(hub_values,values,sizeof hub_values);
 hub_state_at=mono();
 if(ack&&ack==hub_pending){hub_pending=0;hub_result=result;dirty=1;}
 return 1;
}
