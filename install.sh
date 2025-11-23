apt-get update
apt-get install
software-properties-common screen
wget apt-transport-https gnupg-curl
apt-key adv --fetch-keys https://adoptopenjdk.jfrog.io/adoptopenjdk/api/gpg/key/public
sudo add-apt-repository --yes https://adoptopenjdk.jfrog.io/adoptopenjdk/deb/
sudo apt-get update 
apt-get install adoptopenjdk-16-hotspot

